package portal

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/uploads"
)

func quote(s string) string { return site.Quote(s, "/") }

// ------------------------------------------------------------------ uploads

// receive is the request's body (a zip), in a file of its own.
func (p *Portal) receive(r *http.Request) (string, error) {
	path, err := uploads.TempPath(p.incoming, ".zip")
	if err != nil {
		return "", err
	}
	if err := bodyToFile(r, path, uploads.MaxZip); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// upload checks and records one upload; src is a zip file this call removes. Returns the answer for its author.
func (p *Portal) Upload(user *db.User, src, name, version, changelog string) (pyjson.Obj, error) {
	clean := ""
	defer func() {
		for _, path := range []string{src, clean} {
			if path != "" {
				os.Remove(path)
			}
		}
	}()
	if user.Blocked {
		return nil, fail(403, "this account is blocked")
	}
	owner := user.Owner()
	if !owner {
		n, err := p.DB.CountRecentUploads(user.ID, db.ISO(db.Now().Add(-24*time.Hour)))
		if err != nil {
			return nil, err
		}
		if n >= DailyUploads {
			return nil, fail(429, "you uploaded %d times in a day; try again tomorrow", n)
		}
	}
	var err error
	if clean, err = uploads.TempPath(p.incoming, ".zip"); err != nil {
		return nil, err
	}
	info, err := uploads.Inspect(src, clean, strings.TrimSpace(name), strings.TrimSpace(version))
	if err != nil {
		return nil, err
	}
	existing, err := p.DB.Addon(info.Name)
	if err != nil {
		return nil, err
	}
	canonical := info.Name
	if existing != nil {
		canonical = existing.Name
	}
	if existing == nil && !owner {
		waiting, err := p.DB.CountPending(user.ID)
		if err != nil {
			return nil, err
		}
		if waiting >= PendingLimit {
			return nil, fail(429, "%d of your addons already wait for review; add more once they are checked", waiting)
		}
	}
	if v, err := p.DB.Version(canonical, info.Version); err != nil {
		return nil, err
	} else if v != nil {
		return nil, fail(409, "version %s of %s is already uploaded: raise ## Version in the toc", info.Version, canonical)
	}
	fileName := fmt.Sprintf("%s-%s.zip", canonical, info.Version)
	folder := filepath.Join(p.files, canonical)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return nil, err
	}
	dest := filepath.Join(folder, fileName)
	p.mu.Lock()
	if err := os.Rename(clean, dest); err != nil {
		p.mu.Unlock()
		return nil, err
	}
	clean = ""
	info.Name = canonical
	v, a, err := p.DB.AddVersion(user, info.NewVersion(fileName, db.Cut(changelog, uploads.MaxText)), p.ownerNames)
	if db.IsKind(err, db.Forbidden) {
		os.Remove(dest)
	}
	p.mu.Unlock()
	if err != nil {
		return nil, dbError(err)
	}
	if v.Status == "published" {
		p.changed()
	}
	return p.uploadAnswer(a, v, info), nil
}

func (p *Portal) fileURL(addon, file string) string {
	return fmt.Sprintf("%s/files/%s/%s", p.Cfg.PublicURL, quote(addon), quote(file))
}

func (p *Portal) pageURL(addon string) string {
	return fmt.Sprintf("%s/addons/%s", p.Cfg.PublicURL, quote(addon))
}

func (p *Portal) uploadAnswer(a *db.Addon, v *db.Version, info *uploads.Info) pyjson.Obj {
	out := obj("ok", true, "addon", a.Name, "version", v.Version, "status", v.Status, "addon_status", a.Status,
		"folders", info.Folders, "flavors", info.Flavors, "files", info.Files, "size", v.Size, "sha256", v.SHA256)
	switch {
	case v.Status == "published" && a.Status == "approved":
		page := p.pageURL(a.Name)
		out = append(out, obj("page", page, "download", p.fileURL(a.Name, v.File),
			"message", fmt.Sprintf("%s %s is in the catalog: %s", a.Name, v.Version, page))...)
	case v.Status == "pending":
		out = out.Set("message", fmt.Sprintf("%s %s is uploaded and waits for the site owner's review. Only an "+
			"addon's first version is reviewed; once it is approved, new versions go out at once.", a.Name, v.Version))
	default:
		out = out.Set("message", fmt.Sprintf("%s %s is uploaded; the addon is not shown in the catalog (%s).",
			a.Name, v.Version, a.Status))
	}
	return out
}

func (p *Portal) UploadFromURL(user *db.User, raw, name, changelog string) (pyjson.Obj, error) {
	if err := uploads.CheckReleaseURL(raw); err != nil {
		return nil, err
	}
	src, err := uploads.TempPath(p.incoming, ".zip")
	if err != nil {
		return nil, err
	}
	if err := uploads.FetchRelease(raw, src); err != nil {
		os.Remove(src)
		return nil, err
	}
	return p.Upload(user, src, name, "", changelog)
}

func (p *Portal) NewSlot(user *db.User, name, changelog string) (pyjson.Obj, error) {
	if user.Blocked {
		return nil, fail(403, "this account is blocked")
	}
	token, err := p.DB.NewSlot(user.ID, db.Cut(name, 64), db.Cut(changelog, uploads.MaxText), 3600)
	if err != nil {
		return nil, err
	}
	u := fmt.Sprintf("%s/api/v1/upload/%s", p.Cfg.PublicURL, token)
	return obj("upload_url", u, "method", "PUT", "expires_in", 3600,
		"curl", fmt.Sprintf(`curl --fail-with-body -T "MyAddon.zip" "%s"`, u),
		"how", "PUT the addon's zip to upload_url once, within an hour (curl -T <zip> <upload_url>); "+
			"the answer says whether it is in the catalog or waits for review."), nil
}

// ------------------------------------------------------------------ an author's addons

var homepageRe = regexp.MustCompile(`^https://[^\s"'<>]{3,300}$`)

// fromGithub refuses to edit the page of a catalog.json addon: it follows its repository (uploads.Merge takes only
// a newer version from the site).
func (p *Portal) fromGithub(name string) error {
	if !p.githubTracked(name) {
		return nil
	}
	repo := "its GitHub repository"
	if e := p.catalogEntry(name); e != nil && e.Repo != nil && *e.Repo != "" {
		repo = *e.Repo
	}
	return fail(409, "%s comes from %s: change its README, toc or logo there", name, repo)
}

// EditAddon changes an addon's texts; fields missing or nil stay as they are.
func (p *Portal) EditAddon(user *db.User, name string, fields map[string]any) error {
	if err := p.fromGithub(name); err != nil {
		return err
	}
	var info db.Info
	limits := map[string]int{"title": 100, "homepage": 300, "license": 60, "description": uploads.MaxText, "kind": 10}
	for _, key := range []string{"title", "homepage", "license", "description", "kind"} {
		raw, ok := fields[key]
		if !ok || raw == nil {
			continue
		}
		value := strings.TrimSpace(fmt.Sprint(raw))
		if s, ok := raw.(string); ok {
			value = strings.TrimSpace(s)
		}
		if key == "homepage" && value != "" && !homepageRe.MatchString(value) {
			return fail(400, "the website must be an https:// address")
		}
		if key == "kind" && value != "addon" && value != "library" {
			return fail(400, "kind is addon or library")
		}
		value = db.Cut(value, limits[key])
		switch key {
		case "title":
			info.Title = &value
		case "homepage":
			info.Homepage = &value
		case "license":
			info.License = &value
		case "description":
			info.Description = &value
		case "kind":
			info.Kind = &value
		}
	}
	if _, err := p.DB.UpdateInfo(user, name, info); err != nil {
		return dbError(err)
	}
	p.changed()
	return nil
}

func (p *Portal) SetLogo(user *db.User, name string, png []byte) error {
	if err := p.fromGithub(name); err != nil {
		return err
	}
	if err := uploads.CheckLogo(png); err != nil {
		return err
	}
	if err := p.DB.SetLogo(user, name, png); err != nil {
		return dbError(err)
	}
	p.changed()
	return nil
}

func (p *Portal) AddonInfo(a *db.Addon, versions int) (pyjson.Obj, error) {
	vs, err := p.DB.Versions(a.Name)
	if err != nil {
		return nil, err
	}
	entry := p.catalogEntry(a.Name)
	live := entry != nil || (a.Status == "approved" && slices.ContainsFunc(vs, func(v *db.Version) bool {
		return v.Status == "published"
	}))
	list := []any{}
	for i, v := range vs {
		if i >= versions {
			break
		}
		list = append(list, obj("version", v.Version, "status", v.Status, "uploaded", v.Created, "size", v.Size,
			"sha256", v.SHA256, "download", p.fileURL(a.Name, v.File)))
	}
	source, title := "upload", a.Title
	if p.githubTracked(a.Name) {
		source = "github"
	}
	out := obj("name", a.Name, "source", source)
	if entry != nil {
		out = out.Set("version", entry.Version)
		if entry.Repo != nil && *entry.Repo != "" {
			out = out.Set("repo", *entry.Repo).Set("github", entry.GitHub)
		}
		if title == "" {
			title = entry.Title
		}
	}
	out = append(out, obj("status", a.Status, "kind", a.Kind, "title", title, "homepage", a.Homepage,
		"license", a.License, "review_note", a.ReviewNote, "has_logo", len(a.Logo) > 0, "created", a.Created,
		"updated", a.Updated, "versions", list)...)
	if live {
		out = out.Set("page", p.pageURL(a.Name))
	}
	return out, nil
}

func (p *Portal) AddonInfos(uid int64, versions int) ([]any, error) {
	mine, err := p.DB.AddonsOf(uid)
	if err != nil {
		return nil, err
	}
	out := []any{}
	for _, a := range mine {
		info, err := p.AddonInfo(a, versions)
		if err != nil {
			return nil, err
		}
		out = append(out, info)
	}
	return out, nil
}

func (p *Portal) Me(user *db.User) (pyjson.Obj, error) {
	addons, err := p.AddonInfos(user.ID, 3)
	if err != nil {
		return nil, err
	}
	return obj("id", user.ID, "battletag", user.BattleTag, "battlenet_id", user.BnetID, "role", user.Role,
		"addons", addons), nil
}

// ------------------------------------------------------------------ moderation

func needOwner(user *db.User) error {
	if !user.Owner() {
		return fail(403, "only the site owner can do this")
	}
	return nil
}

func (p *Portal) Queue() ([]pyjson.Obj, error) {
	queued, err := p.DB.Queue()
	if err != nil {
		return nil, err
	}
	out := []pyjson.Obj{}
	for _, q := range queued {
		a := q.Addon
		versions := []any{}
		for _, v := range q.Versions {
			meta := pyjson.Obj{}
			if m, err := pyjson.Loads([]byte(v.Meta)); err == nil {
				if o, ok := m.(pyjson.Obj); ok {
					meta = o
				}
			}
			entry := obj("version", v.Version, "uploaded", v.Created, "size", v.Size, "sha256", v.SHA256,
				"changelog", db.Cut(v.Changelog, 2000), "download", p.fileURL(a.Name, v.File))
			for _, k := range []string{"folders", "flavors", "files", "unpacked", "toc"} {
				entry = append(entry, pyjson.KV{K: k, V: meta.Get(k)})
			}
			versions = append(versions, entry)
		}
		reviews := []any{}
		for _, r := range q.Reviews {
			reviews = append(reviews, obj("reviewer", r.Reviewer, "verdict", r.Verdict, "note", r.Note, "at", r.Created))
		}
		out = append(out, obj("name", a.Name, "author", a.OwnerTag, "author_id", q.OwnerUID, "uploaded", a.Created,
			"title", a.Title, "description", db.Cut(a.Description, 2000), "versions", versions, "reviews", reviews))
	}
	return out, nil
}

func (p *Portal) Moderate(user *db.User, name, action, note string) (pyjson.Obj, error) {
	if err := needOwner(user); err != nil {
		return nil, err
	}
	if action == "delete" {
		return p.Delete(user, name)
	}
	switch action {
	case "approve", "reject", "hide", "restore":
	default:
		return nil, fail(400, "action is approve, reject, hide, restore or delete")
	}
	a, err := p.DB.Moderate(user.ID, name, action, db.Cut(note, 2000))
	if err != nil {
		return nil, dbError(err)
	}
	p.changed()
	return obj("ok", true, "addon", a.Name, "status", a.Status), nil
}

func (p *Portal) Delete(user *db.User, name string) (pyjson.Obj, error) {
	if err := needOwner(user); err != nil {
		return nil, err
	}
	name, err := p.DB.DeleteAddon(user.ID, name)
	if err != nil {
		return nil, dbError(err)
	}
	if name != "" && !strings.ContainsAny(name, `/\`) && name != "." && name != ".." {
		os.RemoveAll(filepath.Join(p.files, name))
	}
	p.changed()
	return obj("ok", true, "addon", name, "status", "deleted"), nil
}

func (p *Portal) VersionVisibility(user *db.User, name, version string, hidden bool) (pyjson.Obj, error) {
	if err := needOwner(user); err != nil {
		return nil, err
	}
	v, err := p.DB.SetVersionStatus(user.ID, name, version, hidden)
	if err != nil {
		return nil, dbError(err)
	}
	p.changed()
	return obj("ok", true, "addon", v.Addon, "version", v.Version, "status", v.Status), nil
}

func (p *Portal) Block(user *db.User, key string, blocked bool) (pyjson.Obj, error) {
	if err := needOwner(user); err != nil {
		return nil, err
	}
	target, err := p.DB.FindUser(key)
	if err != nil {
		return nil, err
	}
	if target == nil {
		return nil, fail(404, "no account %s", key)
	}
	if target.Owner() {
		return nil, fail(400, "the site owner can't be blocked")
	}
	if _, err := p.DB.SetBlocked(user.ID, target.ID, blocked); err != nil {
		return nil, err
	}
	p.changed()
	return obj("ok", true, "user", target.BattleTag, "blocked", blocked), nil
}

func (p *Portal) Review(user *db.User, name, version, verdict, note, reviewer string) (pyjson.Obj, error) {
	if err := needOwner(user); err != nil {
		return nil, err
	}
	switch verdict {
	case "ok", "concern", "reject", "note":
	default:
		return nil, fail(400, "verdict is ok, concern, reject or note")
	}
	rid, err := p.DB.AddReview(or(reviewer, "key:"+user.BattleTag), name, version, verdict, note)
	if err != nil {
		return nil, dbError(err)
	}
	return obj("ok", true, "review", rid), nil
}

// jsonArgs decodes a JSON object body.
func jsonArgs(body []byte) (map[string]any, error) {
	if strings.TrimSpace(string(body)) == "" {
		return map[string]any{}, nil
	}
	var data any
	if err := json.Unmarshal(body, &data); err != nil {
		return nil, fail(400, "the body is not JSON")
	}
	m, ok := data.(map[string]any)
	if !ok {
		return nil, fail(400, "the body must be a JSON object")
	}
	return m, nil
}
