// Package uploads is what happens to an uploaded addon: checking a zip and packing it again, fetching one from a
// GitHub release, and the catalog records of the published ones (the fields catalog.ReadAddon gives a
// GitHub-tracked addon, with "source": "upload").
//
// A zip is taken apart and packed again, so the file people download holds only the addon folders, with nothing
// the game can't use: no paths outside the folders, no links, no programs, no hidden files.
package uploads

import (
	"archive/zip"
	"compress/flate"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/markup"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"golang.org/x/text/encoding/charmap"
)

const (
	MaxZip      = 25 << 20  // the upload
	MaxUnpacked = 200 << 20 // all files, unpacked
	MaxEntry    = 64 << 20  // one file, unpacked
	MaxFiles    = 5000
	MaxLogo     = 1 << 20
	MaxText     = 100_000 // description, changelog
)

// Allowed are the kinds of file an addon may ship. Anything else (programs, scripts for the system, archives) is
// refused.
var Allowed = set("lua", "xml", "toc", "tga", "blp", "ttf", "otf", "ogg", "mp3", "wav", "txt", "md", "markdown",
	"html", "htm", "json", "yml", "yaml", "png", "jpg", "jpeg", "gif", "bmp", "m2", "skin", "anim", "bls", "csv", "tsv",
	"cfg", "ini", "svg", "lic", "license", "pkgmeta", "luacheckrc", "rst", "adoc", "properties", "db2", "dbc", "wtf")

var (
	junkDirs  = set("__MACOSX", ".git", ".github", ".svn", ".hg", ".idea", ".vscode", ".release")
	junkFiles = set(".DS_Store", "Thumbs.db", "desktop.ini", "ehthumbs.db")
	nameRe    = regexp.MustCompile(`^[!A-Za-z0-9_][A-Za-z0-9_.!+-]{0,63}$`)
	reserved  = regexp.MustCompile(`(?i)\.(json|md|png)$`)
	versionRe = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z._+~-]{0,39}$`)
	releaseRe = regexp.MustCompile(`(?i)^/[\p{L}\p{N}_.-]+/[\p{L}\p{N}_.-]+/releases/download/[^/]+/[^/]+\.zip$`)
	homeRe    = regexp.MustCompile(`^https://[^\s"'<>]+$`)
	splitNums = regexp.MustCompile(`[,\s]+`)
	drive     = regexp.MustCompile(`^[A-Za-z]:`)
	// GitHubHosts are where a release's download may go.
	GitHubHosts = set("github.com", "objects.githubusercontent.com", "release-assets.githubusercontent.com",
		"codeload.github.com")
)

func set(items ...string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

// Error is an upload that can't go in; the message tells its author what to change.
type Error struct{ Msg string }

func (e *Error) Error() string { return e.Msg }

func fail(format string, a ...any) error { return &Error{fmt.Sprintf(format, a...)} }

// IsError reports whether err is an Error (the author's to fix) rather than the server's.
func IsError(err error) bool {
	var e *Error
	return errors.As(err, &e)
}

// ValidName reports whether name can be an addon's (folder's) name.
func ValidName(name string) bool {
	return nameRe.MatchString(name) && !strings.HasSuffix(name, ".") && !reserved.MatchString(name)
}

// TagName is a BattleTag without its number (Name#1234 -> Name): what the catalog shows as an uploader's name.
func TagName(battletag string) string {
	name, _, _ := strings.Cut(battletag, "#")
	return name
}

// cleanPath is a zip entry's path as its parts, or nil for a path that points outside the archive.
func cleanPath(name string) []string {
	name = strings.ReplaceAll(name, "\\", "/")
	if strings.HasPrefix(name, "/") || drive.MatchString(name) {
		return nil
	}
	for _, r := range name {
		if r < 32 {
			return nil
		}
	}
	var parts []string
	for _, p := range strings.Split(name, "/") {
		if p == "." || p == ".." {
			return nil
		}
		if p != "" {
			parts = append(parts, p)
		}
	}
	return parts
}

func isJunk(parts []string) bool {
	for _, p := range parts[:len(parts)-1] {
		if junkDirs[p] || strings.HasPrefix(p, ".") {
			return true
		}
	}
	last := parts[len(parts)-1]
	return junkFiles[last] || strings.HasPrefix(last, ".")
}

// tocNames are the folder's own toc files (Folder.toc, Folder_Mainline.toc, Folder-Classic.toc...), base one first.
func tocNames(folder string, files [][]string) [][]string {
	own := regexp.MustCompile(`(?i)^` + regexp.QuoteMeta(folder) + `(?:[-_][\p{L}\p{N}_]+)?\.toc$`)
	var found [][]string
	for _, f := range files {
		if len(f) == 2 && f[0] == folder && own.MatchString(f[1]) {
			found = append(found, f)
		}
	}
	base := strings.ToLower(folder + ".toc")
	sort.SliceStable(found, func(i, j int) bool {
		a, b := strings.ToLower(found[i][1]), strings.ToLower(found[j][1])
		if (a == base) != (b == base) {
			return a == base
		}
		return a < b
	})
	return found
}

// decode is bytes as Python's decode("utf-8-sig", "replace") gives them.
func decode(data []byte) string {
	data = []byte(strings.TrimPrefix(string(data), "\ufeff"))
	if utf8.Valid(data) {
		return string(data)
	}
	var b strings.Builder
	for len(data) > 0 {
		r, n := utf8.DecodeRune(data)
		b.WriteRune(r) // (an invalid byte is utf8.RuneError, U+FFFD)
		data = data[n:]
	}
	return b.String()
}

func readText(f *zip.File, limit int64) (string, error) {
	r, err := f.Open()
	if err != nil {
		return "", badZip(err)
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, limit))
	if err != nil {
		return "", badZip(err)
	}
	return decode(data), nil
}

func badZip(err error) error {
	if errors.Is(err, zip.ErrChecksum) || errors.Is(err, zip.ErrFormat) || errors.Is(err, zip.ErrAlgorithm) ||
		errors.Is(err, io.ErrUnexpectedEOF) || isCorrupt(err) {
		return fail("the zip is damaged: %v", err)
	}
	return err
}

func isCorrupt(err error) bool {
	var c flate.CorruptInputError
	return errors.As(err, &c)
}

// entryName is a zip entry's name as Python reads it: UTF-8 when the entry says so, else code page 437.
func entryName(f *zip.File) string {
	if f.Flags&0x800 != 0 || isASCII(f.Name) {
		return f.Name
	}
	s, err := charmap.CodePage437.NewDecoder().String(f.Name)
	if err != nil {
		return f.Name
	}
	return s
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func cut(s string, n int) string { return db.Cut(s, n) }

func short(s string) string { return cut(s, 200) }

// Info is what an upload is: the fields Inspect read from its zip.
type Info struct {
	Name                 string
	Version              string
	Folders              []string
	Toc                  catalog.Toc // (each value cut to 500 characters)
	Title                string
	Notes                pyjson.Obj // language -> notes, in the toc's order
	Author               string
	Flavors              []string
	Interface            []int
	Dependencies         []string
	OptionalDependencies []string
	CurseForge           string
	Homepage             string
	License              string
	Description          string
	Files                int
	Unpacked             int64
	SHA256               string
	Size                 int64
	Kind                 string // ("" for an addon: the uploader may say "library")
}

// TocObj is the toc's fields as an ordered JSON object.
func (i *Info) TocObj() pyjson.Obj {
	o := pyjson.Obj{}
	for _, k := range i.Toc.Keys {
		o = append(o, pyjson.KV{K: k, V: i.Toc.Fields[k]})
	}
	return o
}

// Meta is what a version keeps of its zip (versions.meta), in the Python server's key order.
func (i *Info) Meta() pyjson.Obj {
	return pyjson.Obj{
		{K: "folders", V: i.Folders}, {K: "flavors", V: i.Flavors}, {K: "interface", V: i.Interface},
		{K: "toc", V: i.TocObj()}, {K: "notes", V: i.Notes}, {K: "title", V: i.Title}, {K: "author", V: i.Author},
		{K: "dependencies", V: i.Dependencies}, {K: "optional_dependencies", V: i.OptionalDependencies},
		{K: "curseforge", V: i.CurseForge}, {K: "files", V: i.Files}, {K: "unpacked", V: i.Unpacked},
	}
}

// NewVersion is the upload as the database records it.
func (i *Info) NewVersion(file, changelog string) db.NewVersion {
	return db.NewVersion{Name: i.Name, Version: i.Version, Folders: i.Folders, Kind: i.Kind, Title: i.Title,
		Description: i.Description, Homepage: i.Homepage, License: i.License, File: file, SHA256: i.SHA256,
		Size: i.Size, Changelog: changelog, Meta: i.Meta()}
}

type entry struct {
	parts []string
	file  *zip.File
}

// Inspect checks the zip at src and writes the clean copy to dest. wantName and wantVersion, when given, say
// which folder is the addon and what its version is. An *Error says what is wrong with the zip.
func Inspect(src, dest, wantName, wantVersion string) (*Info, error) {
	st, err := os.Stat(src)
	if err != nil {
		return nil, err
	}
	if st.Size() > MaxZip {
		return nil, fail("the zip is larger than %d MB", MaxZip>>20)
	}
	zr, err := zip.OpenReader(src)
	if err != nil && !errors.Is(err, zip.ErrInsecurePath) {
		return nil, fail("this is not a zip file")
	}
	defer zr.Close()
	if len(zr.File) > MaxFiles {
		return nil, fail("the zip has more than %d files", MaxFiles)
	}
	var kept []entry
	var refused []string
	var total int64
	for _, f := range zr.File {
		name := entryName(f)
		parts := cleanPath(name)
		if parts == nil {
			return nil, fail("the zip has a path outside its folder: %s", short(name))
		}
		if f.Flags&0x1 != 0 {
			return nil, fail("the zip has an encrypted file: %s", short(name))
		}
		if (f.ExternalAttrs>>16)&0o170000 == 0o120000 {
			return nil, fail("the zip has a link: %s", short(name))
		}
		if strings.HasSuffix(name, "/") || isJunk(parts) {
			continue
		}
		last := parts[len(parts)-1]
		ext := ""
		if i := strings.LastIndex(last, "."); i >= 0 {
			ext = strings.ToLower(last[i+1:])
		}
		path := strings.Join(parts, "/")
		if ext != "" && !Allowed[ext] {
			refused = append(refused, path)
			continue
		}
		if f.UncompressedSize64 > MaxEntry {
			return nil, fail("%s is larger than %d MB", path, MaxEntry>>20)
		}
		total += int64(f.UncompressedSize64)
		kept = append(kept, entry{parts, f})
	}
	if len(refused) > 0 {
		more := ""
		if len(refused) > 10 {
			more = fmt.Sprintf(" and %d more", len(refused)-10)
			refused = refused[:10]
		}
		return nil, fail("files of these kinds can't be in an addon: %s%s", strings.Join(refused, ", "), more)
	}
	if total > MaxUnpacked {
		return nil, fail("the addon is larger than %d MB unpacked", MaxUnpacked>>20)
	}
	if len(kept) == 0 {
		return nil, fail("the zip is empty")
	}

	// A zip that wraps the addon folders in one more folder (MyAddon-1.2/MyAddon/MyAddon.toc) is unwrapped.
	paths := func() [][]string {
		out := make([][]string, len(kept))
		for i, e := range kept {
			out[i] = e.parts
		}
		return out
	}
	roots := map[string]bool{}
	for _, e := range kept {
		roots[e.parts[0]] = true
	}
	if len(roots) == 1 {
		root := kept[0].parts[0]
		var inner [][]string
		innerFolders := map[string]bool{}
		for _, e := range kept {
			if len(e.parts) > 1 {
				inner = append(inner, e.parts[1:])
				if len(e.parts) > 2 {
					innerFolders[e.parts[1]] = true
				}
			}
		}
		found := false
		for f := range innerFolders {
			if len(tocNames(f, inner)) > 0 {
				found = true
				break
			}
		}
		if len(tocNames(root, paths())) == 0 && found {
			var unwrapped []entry
			for _, e := range kept {
				if len(e.parts) > 1 {
					unwrapped = append(unwrapped, entry{e.parts[1:], e.file})
				}
			}
			kept = unwrapped
		}
	}
	files := paths()
	for _, p := range files {
		if len(p) == 1 {
			return nil, fail("the zip must hold the addon's folder (MyAddon/MyAddon.toc), not loose files like %s", p[0])
		}
	}
	folderSet := map[string]bool{}
	for _, p := range files {
		folderSet[p[0]] = true
	}
	var folders []string
	for f := range folderSet {
		folders = append(folders, f)
	}
	sort.Slice(folders, func(i, j int) bool {
		a, b := strings.ToLower(folders[i]), strings.ToLower(folders[j])
		if a != b {
			return a < b
		}
		return folders[i] < folders[j]
	})
	for _, folder := range folders {
		if !ValidName(folder) {
			return nil, fail("%s can't be an addon folder's name (letters, digits and _ . ! + - only)", pyRepr(folder))
		}
		if len(tocNames(folder, files)) == 0 {
			return nil, fail("the folder %s has no %s.toc", folder, folder)
		}
	}

	var main string
	switch {
	case wantName != "":
		for _, f := range folders {
			if strings.EqualFold(f, wantName) {
				main = f
				break
			}
		}
		if main == "" {
			return nil, fail("the zip has no folder %s (it has %s)", wantName, strings.Join(folders, ", "))
		}
	case len(folders) == 1:
		main = folders[0]
	default:
		for _, f := range folders {
			all := true
			for _, o := range folders {
				if !strings.HasPrefix(strings.ToLower(o), strings.ToLower(f)) {
					all = false
					break
				}
			}
			if all {
				main = f
				break
			}
		}
		if main == "" {
			return nil, fail("the zip has several addon folders (%s): say which one is the addon (name)", strings.Join(folders, ", "))
		}
	}

	byPath := map[string]*zip.File{}
	for _, e := range kept {
		byPath[strings.Join(e.parts, "/")] = e.file
	}
	tocs := tocNames(main, files)
	var toc catalog.Toc
	interfaces := []int{}
	seen := map[int]bool{}
	for i, t := range tocs {
		text, err := readText(byPath[strings.Join(t, "/")], MaxText*4)
		if err != nil {
			return nil, err
		}
		fields := catalog.ParseToc(text)
		if i == 0 {
			toc = fields
		}
		for _, part := range splitNums.Split(fields.Get("Interface"), -1) {
			if n, err := strconv.Atoi(part); err == nil && isDigits(part) && !seen[n] {
				seen[n] = true
				interfaces = append(interfaces, n)
			}
		}
	}
	version := wantVersion
	if version == "" {
		version = toc.Get("Version")
	}
	version = strings.TrimSpace(version)
	if len(version) > 1 && version[0] == 'v' && version[1] >= '0' && version[1] <= '9' {
		version = version[1:]
	}
	if version == "" {
		return nil, fail("%s.toc has no ## Version: line; add one (or give the version)", main)
	}
	if strings.Contains(version, "@") || !versionRe.MatchString(version) {
		return nil, fail("%s is not a version (use something like 1.2.3)", pyRepr(cut(version, 60)))
	}
	notes := pyjson.Obj{}
	if v := toc.Get("Notes"); v != "" {
		notes = notes.Set("en", cut(v, 300))
	}
	for _, key := range toc.Keys {
		if strings.HasPrefix(key, "Notes-") && len(key) == 10 {
			if loc, ok := catalog.Locales[key[6:]]; ok && toc.Get(key) != "" {
				notes = notes.Set(loc, cut(toc.Get(key), 300))
			}
		}
	}
	description := ""
	for _, readme := range []string{"README.md", "readme.md", "Readme.md", "README.txt"} {
		if f := byPath[main+"/"+readme]; f != nil {
			text, err := readText(f, MaxText*4)
			if err != nil {
				return nil, err
			}
			description = cut(text, MaxText)
			break
		}
	}
	homepage := ""
	for _, k := range []string{"X-Website", "X-URL", "X-Homepage"} {
		if homeRe.MatchString(toc.Get(k)) {
			homepage = toc.Get(k)
			break
		}
	}
	curse := toc.Get("X-Curse-Project-ID")

	// The clean copy: only the addon folders, in a fixed order.
	sum, err := repack(kept, dest)
	if err != nil {
		return nil, err
	}
	out, err := os.Stat(dest)
	if err != nil {
		return nil, err
	}
	deps := toc.Get("Dependencies")
	if deps == "" {
		deps = toc.Get("RequiredDeps")
	}
	clipped := catalog.Toc{Keys: toc.Keys, Fields: map[string]string{}}
	for k, v := range toc.Fields {
		clipped.Fields[k] = cut(v, 500)
	}
	title := cut(catalog.StripColors(toc.Get("Title")), 100)
	if title == "" {
		title = main
	}
	nums := make([]string, len(interfaces))
	for i, n := range interfaces {
		nums[i] = strconv.Itoa(n)
	}
	if !isDigits(curse) {
		curse = ""
	}
	return &Info{
		Name: main, Version: version, Folders: folders, Toc: clipped, Title: title, Notes: notes,
		Author: cut(catalog.StripColors(toc.Get("Author")), 100), Flavors: catalog.FlavorsOf(strings.Join(nums, ",")),
		Interface: interfaces, Dependencies: first(catalog.Deps(deps), 50),
		OptionalDependencies: first(catalog.Deps(toc.Get("OptionalDeps")), 50), CurseForge: curse,
		Homepage: cut(homepage, 300), License: cut(toc.Get("X-License"), 60), Description: description,
		Files: len(kept), Unpacked: total, SHA256: sum, Size: out.Size(),
	}, nil
}

func first(list []string, n int) []string {
	if len(list) > n {
		return list[:n]
	}
	return list
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// pyRepr is a string as Python's %r shows it (in single quotes, unless it has one and no double quote).
func pyRepr(s string) string {
	q := "'"
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		q = `"`
	}
	r := strings.NewReplacer(`\`, `\\`, q, `\`+q, "\n", `\n`, "\r", `\r`, "\t", `\t`)
	return q + r.Replace(s) + q
}

// minDOSDate is 1980-01-01, the first day a zip can say.
const minDOSDate = 0<<9 | 1<<5 | 1

func repack(kept []entry, dest string) (string, error) {
	sorted := append([]entry{}, kept...)
	sort.SliceStable(sorted, func(i, j int) bool {
		a, b := sorted[i].parts, sorted[j].parts
		for k := 0; k < len(a) && k < len(b); k++ {
			if x, y := strings.ToLower(a[k]), strings.ToLower(b[k]); x != y {
				return x < y
			}
		}
		return len(a) < len(b)
	})
	tmp := dest + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return "", err
	}
	defer os.Remove(tmp)
	h := sha256.New()
	w := zip.NewWriter(io.MultiWriter(f, h))
	w.RegisterCompressor(zip.Deflate, func(out io.Writer) (io.WriteCloser, error) {
		return flate.NewWriter(out, flate.BestCompression)
	})
	for _, e := range sorted {
		date, tm := e.file.ModifiedDate, e.file.ModifiedTime
		if date < minDOSDate {
			date, tm = minDOSDate, 0
		}
		fh := &zip.FileHeader{Name: strings.Join(e.parts, "/"), Method: zip.Deflate, ModifiedDate: date,
			ModifiedTime: tm, CreatorVersion: 3<<8 | 20, ExternalAttrs: 0o644 << 16}
		dst, err := w.CreateHeader(fh)
		if err != nil {
			f.Close()
			return "", err
		}
		r, err := e.file.Open()
		if err != nil {
			f.Close()
			return "", badZip(err)
		}
		_, err = io.Copy(dst, r)
		r.Close()
		if err != nil {
			f.Close()
			return "", badZip(err)
		}
	}
	if err := w.Close(); err != nil {
		f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, dest); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// CheckLogo checks that png is a PNG small enough for a logo.
func CheckLogo(png []byte) error {
	if len(png) < len(catalog.PNGMagic) || string(png[:len(catalog.PNGMagic)]) != string(catalog.PNGMagic) {
		return fail("the logo must be a PNG")
	}
	if len(png) > MaxLogo {
		return fail("the logo is larger than 1 MB")
	}
	return nil
}

// ---------------------------------------------------------------------- fetching a zip from a GitHub release

// CheckReleaseURL checks that u is the address of a .zip in a GitHub release.
func CheckReleaseURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || strings.ToLower(u.Hostname()) != "github.com" ||
		!releaseRe.MatchString(u.EscapedPath()) || u.User != nil || (u.Port() != "" && u.Port() != "443") {
		return fail("give the address of a .zip in a GitHub release " +
			"(https://github.com/<owner>/<repo>/releases/download/<tag>/<file>.zip)")
	}
	return nil
}

// Client fetches releases (tests replace it).
var Client = &http.Client{
	Timeout: 60 * time.Second,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 10 {
			return fail("the download went through too many redirects")
		}
		if req.URL.Scheme != "https" || !GitHubHosts[strings.ToLower(req.URL.Hostname())] {
			host := req.URL.Hostname()
			if host == "" {
				host = cut(req.URL.String(), 80)
			}
			return fail("the download went to %s, which is not GitHub", host)
		}
		return nil
	},
}

// FetchRelease downloads a GitHub release's zip to dest (at most MaxZip bytes).
func FetchRelease(raw, dest string) error {
	if err := CheckReleaseURL(raw); err != nil {
		return err
	}
	req, err := http.NewRequest("GET", raw, nil)
	if err != nil {
		return fail("could not download %s: %v", raw, err)
	}
	req.Header.Set("User-Agent", catalog.UserAgent())
	resp, err := Client.Do(req)
	if err != nil {
		var ue *Error
		if errors.As(err, &ue) {
			return ue
		}
		return fail("could not download %s: %v", raw, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fail("GitHub answered %d for %s", resp.StatusCode, raw)
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	n, err := io.Copy(f, io.LimitReader(resp.Body, MaxZip+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fail("could not download %s: %v", raw, err)
	}
	if n > MaxZip {
		return fail("the zip is larger than %d MB", MaxZip>>20)
	}
	return nil
}

// ---------------------------------------------------------------------- the catalog's records

type meta struct {
	Title                string            `json:"title"`
	Notes                map[string]string `json:"notes"`
	Toc                  map[string]string `json:"toc"`
	Flavors              []string          `json:"flavors"`
	Interface            []int             `json:"interface"`
	Author               string            `json:"author"`
	Dependencies         []string          `json:"dependencies"`
	OptionalDependencies []string          `json:"optional_dependencies"`
	CurseForge           string            `json:"curseforge"`
}

func orEmpty[T any](list []T) []T {
	if list == nil {
		return []T{}
	}
	return list
}

// Record is a published upload as a catalog record (the fields catalog.ReadAddon gives, plus
// source/homepage/sha256/size). a must carry its owner's BattleTag (db.Published does).
func Record(a *db.Addon, v *db.Version, siteURL string) *catalog.Addon {
	var m meta
	json.Unmarshal([]byte(v.Meta), &m)
	base := strings.TrimRight(siteURL, "/")
	name := a.Name
	or := func(values ...string) string {
		for _, s := range values {
			if s != "" {
				return s
			}
		}
		return ""
	}
	kind := or(a.Kind, "addon")
	notes := m.Notes
	if notes == nil {
		notes = map[string]string{}
	}
	var license *string
	if l := or(a.License, m.Toc["X-License"]); l != "" {
		license = &l
	}
	notesHTML := ""
	if strings.TrimSpace(v.Changelog) != "" {
		notesHTML = markup.Markdown(v.Changelog, "", "main", 0)
	}
	var curse *string
	if m.CurseForge != "" {
		curse = catalog.Ptr("https://www.curseforge.com/projects/" + m.CurseForge)
	}
	size := v.Size
	rec := &catalog.Addon{
		Name: name, Kind: kind, Title: or(a.Title, m.Title, name), Notes: notes, Version: v.Version,
		TocVersion: m.Toc["Version"], Released: catalog.Ptr(v.Created), Flavors: orEmpty(m.Flavors),
		Interface: orEmpty(m.Interface), Author: catalog.Ptr(or(m.Author, TagName(a.OwnerTag))), License: license,
		Download:         catalog.Ptr(fmt.Sprintf("%s/files/%s/%s", base, pyQuote(name), pyQuote(v.File))),
		ReleaseURL:       catalog.Ptr(fmt.Sprintf("%s/addons/%s", base, pyQuote(name))),
		ReleaseNotesHTML: notesHTML, CurseForge: curse, Dependencies: orEmpty(m.Dependencies),
		OptionalDependencies: orEmpty(m.OptionalDependencies), Readme: a.Description, Source: "upload",
		Homepage: catalog.P(a.Homepage), SHA256: catalog.Ptr(v.SHA256), Size: &size,
	}
	if len(a.Logo) > 0 {
		sum := sha256.Sum256(a.Logo)
		rec.Logo = hex.EncodeToString(sum[:])[:12]
		rec.LogoPNG = base64.StdEncoding.EncodeToString(a.Logo)
	}
	return rec
}

// pyQuote is Python's urllib.parse.quote (safe "/").
func pyQuote(s string) string {
	const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_.-~/"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if strings.IndexByte(safe, s[i]) >= 0 {
			b.WriteByte(s[i])
		} else {
			fmt.Fprintf(&b, "%%%02X", s[i])
		}
	}
	return b.String()
}

// Merge is the snapshot with the published uploads in it. GitHub-tracked addons keep their place; an upload under
// one of their names (only the site owner can make one) gives it the newer version. base is not changed.
func Merge(base *catalog.Snapshot, records []*catalog.Addon) *catalog.Snapshot {
	if base == nil {
		return nil
	}
	snap := base.Clone()
	for _, a := range snap.Addons {
		if a.Source == "" {
			a.Source = "github"
		}
	}
	index := map[string]int{}
	for i, a := range snap.Addons {
		index[strings.ToLower(a.Name)] = i
	}
	for _, r := range records {
		i, ok := index[strings.ToLower(r.Name)]
		if !ok {
			snap.Addons = append(snap.Addons, r)
			continue
		}
		g := snap.Addons[i]
		if catalog.S(r.Released) > catalog.S(g.Released) {
			g.Version, g.TocVersion, g.Released, g.Download = r.Version, r.TocVersion, r.Released, r.Download
			g.ReleaseURL, g.ReleaseNotesHTML, g.Flavors, g.Interface = r.ReleaseURL, r.ReleaseNotesHTML, r.Flavors, r.Interface
			g.SHA256, g.Size, g.Source = r.SHA256, r.Size, r.Source
		}
	}
	return snap
}

// TempPath is a new empty file in folder for an upload.
func TempPath(folder, suffix string) (string, error) {
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(folder, "upload-*"+suffix)
	if err != nil {
		return "", err
	}
	name := f.Name()
	f.Close()
	return filepath.Clean(name), nil
}
