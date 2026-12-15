// Package catalog is the catalog's data: the snapshot of every addon (read from GitHub by sources.go, joined with
// the uploads), the records' fields, and catalog.json, the list of GitHub-tracked addons.
//
// An addon is either tracked on GitHub ("source": "github", ReadAddon) or uploaded by its author to the site
// ("source": "upload": no repo, github or branch; its download and release_url are on this site, homepage is
// optional).
package catalog

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

// Site is catalog.json's "site": the catalog's own facts.
type Site struct {
	Title         string `json:"title"`
	URL           string `json:"url"`
	Author        string `json:"author"`
	GitHub        string `json:"github"`
	Source        string `json:"source"`
	ForeverAddons string `json:"forever_addons"`
}

// Spec is one GitHub-tracked addon of catalog.json.
type Spec struct {
	Name    string `json:"name"`
	Repo    string `json:"repo"`
	Branch  string `json:"branch,omitempty"`
	Kind    string `json:"kind,omitempty"`
	ForkOf  string `json:"fork_of,omitempty"`
	LibStub string `json:"libstub,omitempty"`
	Dataset string `json:"dataset,omitempty"`
	Toc     string `json:"toc,omitempty"`
	License string `json:"license,omitempty"`
	// CurseForge false hides the CurseForge link a toc names.
	CurseForge *bool `json:"curseforge,omitempty"`
	// Logo is the logo's path in the repository: absent for .github/logo.png, false for none.
	Logo json.RawMessage `json:"logo,omitempty"`
}

// Config is catalog.json.
type Config struct {
	Site   Site    `json:"site"`
	Addons []*Spec `json:"addons"`
}

// Names are the names of the GitHub-tracked addons (they belong to the site owner).
func (c *Config) Names() []string {
	out := make([]string, 0, len(c.Addons))
	for _, a := range c.Addons {
		out = append(out, a.Name)
	}
	return out
}

// Addon is one addon's record in the snapshot. Fields that are null in JSON are pointers.
type Addon struct {
	Name                 string            `json:"name"`
	Source               string            `json:"source,omitempty"`
	Kind                 string            `json:"kind"`
	Title                string            `json:"title"`
	Notes                map[string]string `json:"notes"`
	Version              string            `json:"version"`
	TocVersion           string            `json:"toc_version"`
	Released             *string           `json:"released"`
	Flavors              []string          `json:"flavors"`
	Interface            []int             `json:"interface"`
	Author               *string           `json:"author"`
	License              *string           `json:"license"`
	Repo                 *string           `json:"repo"`
	Branch               *string           `json:"branch"`
	GitHub               *string           `json:"github"`
	Download             *string           `json:"download"`
	ReleaseURL           *string           `json:"release_url"`
	ReleaseNotesHTML     string            `json:"release_notes_html"`
	CurseForge           *string           `json:"curseforge"`
	ForkOf               *string           `json:"fork_of"`
	Dependencies         []string          `json:"dependencies"`
	OptionalDependencies []string          `json:"optional_dependencies"`
	Readme               string            `json:"readme"`
	Agents               *string           `json:"agents"`
	Homepage             *string           `json:"homepage,omitempty"`
	SHA256               *string           `json:"sha256,omitempty"`
	Size                 *int64            `json:"size,omitempty"`
	Logo                 string            `json:"logo,omitempty"`
	LogoPNG              string            `json:"logo_png,omitempty"`
	LibStub              *string           `json:"libstub,omitempty"`
	Dataset              string            `json:"dataset,omitempty"`
}

// Change is one version in the program's changelog.
type Change struct {
	Version string   `json:"version"`
	Date    *string  `json:"date"`
	Items   []string `json:"items"`
}

// FARelease is the newest release of the Forever Addons program (its latest.json).
type FARelease struct {
	Version         string   `json:"version"`
	Date            *string  `json:"date"`
	Installer       string   `json:"installer"`
	InstallerSize   *int64   `json:"installer_size"`
	InstallerSHA256 *string  `json:"installer_sha256"`
	Changes         []Change `json:"changes"`
}

// Snapshot is the whole catalog at one moment.
type Snapshot struct {
	Site      Site       `json:"site"`
	Generated string     `json:"generated"`
	Addons    []*Addon   `json:"addons"`
	FARelease *FARelease `json:"fa_release,omitempty"`
}

// S is the string a pointer holds, "" for nil.
func S(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// P is a pointer to s, nil for "" (a field that is null when empty).
func P(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Ptr is a pointer to s, even for "".
func Ptr(s string) *string { return &s }

// Clone is a deep copy of the addon (the slices and the map too).
func (a *Addon) Clone() *Addon {
	c := *a
	c.Notes = make(map[string]string, len(a.Notes))
	for k, v := range a.Notes {
		c.Notes[k] = v
	}
	c.Flavors = append([]string{}, a.Flavors...)
	c.Interface = append([]int{}, a.Interface...)
	c.Dependencies = append([]string{}, a.Dependencies...)
	c.OptionalDependencies = append([]string{}, a.OptionalDependencies...)
	return &c
}

// Normalize gives the lists and the map their empty values instead of null, as the Python records have them.
func (a *Addon) Normalize() {
	if a.Notes == nil {
		a.Notes = map[string]string{}
	}
	if a.Flavors == nil {
		a.Flavors = []string{}
	}
	if a.Interface == nil {
		a.Interface = []int{}
	}
	if a.Dependencies == nil {
		a.Dependencies = []string{}
	}
	if a.OptionalDependencies == nil {
		a.OptionalDependencies = []string{}
	}
	if a.Kind == "" {
		a.Kind = "addon"
	}
}

// Clone is a copy of the snapshot whose addons can be changed.
func (s *Snapshot) Clone() *Snapshot {
	c := *s
	c.Addons = make([]*Addon, len(s.Addons))
	for i, a := range s.Addons {
		c.Addons[i] = a.Clone()
	}
	return &c
}

// Find is the addon of that name or repository name (any case), or nil.
func (s *Snapshot) Find(name string) *Addon {
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return nil
	}
	for _, a := range s.Addons {
		repo := strings.ToLower(S(a.Repo))
		if i := strings.LastIndex(repo, "/"); i >= 0 {
			repo = repo[i+1:]
		}
		if strings.ToLower(a.Name) == name || repo == name {
			return a
		}
	}
	return nil
}

// LoadConfig reads catalog.json.
func LoadConfig(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseConfig(data)
}

// ParseConfig reads catalog.json's bytes.
func ParseConfig(data []byte) (*Config, error) {
	var c Config
	if err := json.Unmarshal(data, &c); err != nil {
		return nil, err
	}
	return &c, nil
}

// LoadSnapshot reads a snapshot file; nil when it can't be read.
func LoadSnapshot(path string) *Snapshot {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return ParseSnapshot(data)
}

// ParseSnapshot reads a snapshot; nil when it is not one.
func ParseSnapshot(data []byte) *Snapshot {
	var s Snapshot
	if err := json.Unmarshal(data, &s); err != nil {
		return nil
	}
	for _, a := range s.Addons {
		a.Normalize()
	}
	return &s
}

// MarshalIndent is JSON with one space of indent and without HTML escapes, as Python's
// json.dumps(..., ensure_ascii=False, indent=1).
func MarshalIndent(v any) ([]byte, error) {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return []byte(strings.TrimSuffix(b.String(), "\n")), nil
}

// SaveJSON writes data to path through a temporary file, so a reader never sees half of it.
func SaveJSON(path string, data any) error {
	body, err := MarshalIndent(data)
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".snapshot-")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(body); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return os.Rename(tmp.Name(), path)
}
