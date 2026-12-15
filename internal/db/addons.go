package db

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/pyjson"
)

// Addon is an uploaded addon's row.
type Addon struct {
	Name        string `json:"name"`
	OwnerID     int64  `json:"owner_id"`
	Status      string `json:"status"`
	Kind        string `json:"kind"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Homepage    string `json:"homepage"`
	License     string `json:"license"`
	Logo        []byte `json:"-"`
	ReviewNote  string `json:"review_note"`
	Created     string `json:"created"`
	Updated     string `json:"updated"`
	// with the owner, where the query joins them
	OwnerTag  string `json:"owner_tag,omitempty"`
	OwnerRole string `json:"owner_role,omitempty"`
}

const addonCols = "a.name, a.owner_id, a.status, a.kind, a.title, a.description, a.homepage, a.license, a.logo, a.review_note, a.created, a.updated"

func scanAddon(row scanner, extra ...any) (*Addon, error) {
	var a Addon
	dest := append([]any{&a.Name, &a.OwnerID, &a.Status, &a.Kind, &a.Title, &a.Description, &a.Homepage, &a.License,
		&a.Logo, &a.ReviewNote, &a.Created, &a.Updated}, extra...)
	if err := row.Scan(dest...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &a, nil
}

func scanAddons(rows *sql.Rows, err error, extra func(a *Addon) []any) ([]*Addon, error) {
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Addon{}
	for rows.Next() {
		var a *Addon
		var e error
		if extra != nil {
			holder := &Addon{}
			a, e = scanAddon(rows, extra(holder)...)
			if a != nil {
				a.OwnerTag, a.OwnerRole = holder.OwnerTag, holder.OwnerRole
			}
		} else {
			a, e = scanAddon(rows)
		}
		if e != nil {
			return nil, e
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// Version is one uploaded version of an addon.
type Version struct {
	ID         int64  `json:"id"`
	Addon      string `json:"addon"`
	Version    string `json:"version"`
	Status     string `json:"status"`
	File       string `json:"file"`
	SHA256     string `json:"sha256"`
	Size       int64  `json:"size"`
	Meta       string `json:"meta"`
	Changelog  string `json:"changelog"`
	UploaderID int64  `json:"uploader_id"`
	Created    string `json:"created"`
}

const versionCols = "v.id, v.addon, v.version, v.status, v.file, v.sha256, v.size, v.meta, v.changelog, v.uploader_id, v.created"

func scanVersion(row scanner, extra ...any) (*Version, error) {
	var v Version
	dest := append([]any{&v.ID, &v.Addon, &v.Version, &v.Status, &v.File, &v.SHA256, &v.Size, &v.Meta, &v.Changelog,
		&v.UploaderID, &v.Created}, extra...)
	if err := row.Scan(dest...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	return &v, nil
}

// Addon is the addon of that name (any case), nil for none.
func (d *DB) Addon(name string) (*Addon, error) {
	return scanAddon(d.QueryRow("SELECT "+addonCols+" FROM addons a WHERE name = ?", name))
}

// Versions are an addon's versions, newest first, only those of the statuses given (none: all).
func (d *DB) Versions(name string, statuses ...string) ([]*Version, error) {
	rows, err := d.Query("SELECT "+versionCols+" FROM versions v WHERE addon = ? ORDER BY created DESC, id DESC", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []*Version{}
	for rows.Next() {
		v, err := scanVersion(rows)
		if err != nil {
			return nil, err
		}
		if len(statuses) == 0 || contains(statuses, v.Status) {
			out = append(out, v)
		}
	}
	return out, rows.Err()
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// Version is one version of an addon, nil for none.
func (d *DB) Version(name, version string) (*Version, error) {
	return scanVersion(d.QueryRow("SELECT "+versionCols+" FROM versions v WHERE addon = ? AND version = ?", name, version))
}

// VersionFile is the version whose zip has that file name, with what decides who may download it.
type VersionFile struct {
	Version
	AddonStatus string
	OwnerID     int64
	Blocked     bool
}

// VersionByFile finds a version by its addon and zip name.
func (d *DB) VersionByFile(addon, file string) (*VersionFile, error) {
	var vf VersionFile
	var blocked int64
	v, err := scanVersion(d.QueryRow("SELECT "+versionCols+", a.status, a.owner_id, u.blocked FROM versions v "+
		"JOIN addons a ON a.name = v.addon JOIN users u ON u.id = a.owner_id WHERE v.addon = ? AND v.file = ?", addon, file),
		&vf.AddonStatus, &vf.OwnerID, &blocked)
	if err != nil || v == nil {
		return nil, err
	}
	vf.Version = *v
	vf.Blocked = blocked != 0
	return &vf, nil
}

// AddonsOf are a user's addons by name.
func (d *DB) AddonsOf(uid int64) ([]*Addon, error) {
	rows, err := d.Query("SELECT "+addonCols+" FROM addons a WHERE owner_id = ? ORDER BY name", uid)
	return scanAddons(rows, err, nil)
}

// AllAddons are the newest-changed addons with their owners (the site owner's page).
func (d *DB) AllAddons(limit int) ([]*Addon, error) {
	rows, err := d.Query("SELECT "+addonCols+", u.battletag, u.role FROM addons a JOIN users u ON u.id = a.owner_id ORDER BY a.updated DESC LIMIT ?", limit)
	return scanAddons(rows, err, func(a *Addon) []any { return []any{&a.OwnerTag, &a.OwnerRole} })
}

// Published is an approved addon with its newest published version, for the catalog.
type Published struct {
	Addon   *Addon
	Version *Version
}

// Published are the approved addons of authors who are not blocked, each with its newest published version.
func (d *DB) Published() ([]Published, error) {
	rows, err := d.Query("SELECT " + addonCols + ", u.battletag, u.role FROM addons a JOIN users u ON u.id = a.owner_id " +
		"WHERE a.status = 'approved' AND u.blocked = 0 ORDER BY a.name")
	addons, err := scanAddons(rows, err, func(a *Addon) []any { return []any{&a.OwnerTag, &a.OwnerRole} })
	if err != nil {
		return nil, err
	}
	var out []Published
	for _, a := range addons {
		v, err := scanVersion(d.QueryRow("SELECT "+versionCols+" FROM versions v WHERE addon = ? AND status = 'published' "+
			"ORDER BY created DESC, id DESC LIMIT 1", a.Name))
		if err != nil {
			return nil, err
		}
		if v != nil {
			out = append(out, Published{a, v})
		}
	}
	return out, nil
}

// Review is a reviewer's note on an addon (the site owner's decisions too).
type Review struct {
	ID        int64  `json:"id"`
	Addon     string `json:"addon"`
	VersionID *int64 `json:"version_id"`
	Reviewer  string `json:"reviewer"`
	Verdict   string `json:"verdict"`
	Note      string `json:"note"`
	Created   string `json:"created"`
}

// Queued is an addon waiting for the site owner, with its pending versions and reviews.
type Queued struct {
	Addon    *Addon
	OwnerUID int64
	Versions []*Version
	Reviews  []Review
}

// Queue are the addons waiting for the site owner, oldest first.
func (d *DB) Queue() ([]Queued, error) {
	var uids []int64
	rows, err := d.Query("SELECT " + addonCols + ", u.battletag, u.id FROM addons a JOIN users u ON u.id = a.owner_id " +
		"WHERE a.status = 'pending' AND u.blocked = 0 ORDER BY a.created")
	if err != nil {
		return nil, err
	}
	var addons []*Addon
	for rows.Next() {
		var tag string
		var uid int64
		a, err := scanAddon(rows, &tag, &uid)
		if err != nil {
			rows.Close()
			return nil, err
		}
		a.OwnerTag, a.Logo = tag, nil
		addons = append(addons, a)
		uids = append(uids, uid)
	}
	rows.Close()
	out := []Queued{}
	for i, a := range addons {
		vs, err := d.Versions(a.Name, "pending")
		if err != nil {
			return nil, err
		}
		reviews, err := d.Reviews(a.Name)
		if err != nil {
			return nil, err
		}
		out = append(out, Queued{a, uids[i], vs, reviews})
	}
	return out, nil
}

// Reviews are an addon's reviews, oldest first.
func (d *DB) Reviews(name string) ([]Review, error) {
	rows, err := d.Query("SELECT id, addon, version_id, reviewer, verdict, note, created FROM reviews WHERE addon = ? ORDER BY created", name)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Review{}
	for rows.Next() {
		var r Review
		if err := rows.Scan(&r.ID, &r.Addon, &r.VersionID, &r.Reviewer, &r.Verdict, &r.Note, &r.Created); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// CountRecentUploads is how many versions a user uploaded since a time (ISO).
func (d *DB) CountRecentUploads(uid int64, since string) (int, error) {
	var n int
	err := d.QueryRow("SELECT COUNT(*) FROM versions WHERE uploader_id = ? AND created > ?", uid, since).Scan(&n)
	return n, err
}

// CountPending is how many of a user's addons wait for review.
func (d *DB) CountPending(uid int64) (int, error) {
	var n int
	err := d.QueryRow("SELECT COUNT(*) FROM addons WHERE owner_id = ? AND status = 'pending'", uid).Scan(&n)
	return n, err
}

// NewVersion is an upload that passed the checks (uploads.Inspect), to record.
type NewVersion struct {
	Name, Version      string
	Folders            []string
	Kind               string
	Title, Description string
	Homepage, License  string
	File, SHA256       string
	Size               int64
	Changelog          string
	Meta               pyjson.Obj // the version's meta: toc fields, flavors, files...
}

// AddVersion records an upload. ownerNames are the names of the site owner's addons (catalog.json). Returns the
// version and the addon as they are now; an *Error says why one is refused.
func (d *DB) AddVersion(user *User, nv NewVersion, ownerNames map[string]bool) (*Version, *Addon, error) {
	name, version := nv.Name, nv.Version
	isOwner := user.Owner()
	var vid int64
	err := d.Tx(func(tx *sql.Tx) error {
		addon, err := scanAddon(tx.QueryRow("SELECT "+addonCols+" FROM addons a WHERE name = ?", name))
		if err != nil {
			return err
		}
		for _, folder := range nv.Folders {
			if strings.EqualFold(folder, name) {
				continue
			}
			var other int64
			err := tx.QueryRow("SELECT owner_id FROM addons WHERE name = ?", folder).Scan(&other)
			if err != nil && err != sql.ErrNoRows {
				return err
			}
			if (err == nil && other != user.ID) || (ownerNames[strings.ToLower(folder)] && !isOwner) {
				return fail(Forbidden, "folder %s belongs to another addon in the catalog", folder)
			}
		}
		if ownerNames[strings.ToLower(name)] && !isOwner {
			return fail(Forbidden, "the name %s belongs to an addon of the site owner", name)
		}
		var status string
		if addon == nil {
			status = "pending"
			if isOwner {
				status = "approved"
			}
			kind := nv.Kind
			if kind == "" {
				kind = "addon"
			}
			if _, err := tx.Exec("INSERT INTO addons (name, owner_id, status, kind, title, description, homepage, license, "+
				"created, updated) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", name, user.ID, status, kind, nv.Title,
				nv.Description, nv.Homepage, nv.License, NowISO(), NowISO()); err != nil {
				return err
			}
			if err := logEntry(tx, user.ID, "addon.create", name, pyjson.Obj{{K: "status", V: status}}); err != nil {
				return err
			}
		} else {
			if addon.OwnerID != user.ID && !isOwner {
				return fail(Forbidden, "the addon %s belongs to another author", addon.Name)
			}
			if addon.Status == "hidden" && !isOwner {
				return fail(Forbidden, "the addon %s was taken down by the site owner", addon.Name)
			}
			status = addon.Status
			if status == "rejected" {
				status = "pending" // (a new version asks again)
				if isOwner {
					status = "approved"
				}
				if _, err := tx.Exec("UPDATE addons SET status = ?, updated = ? WHERE name = ?", status, NowISO(), name); err != nil {
					return err
				}
				if err := logEntry(tx, user.ID, "addon.resubmit", name, pyjson.Obj{{K: "status", V: status}}); err != nil {
					return err
				}
			}
			name = addon.Name
		}
		var one int
		err = tx.QueryRow("SELECT 1 FROM versions WHERE addon = ? AND version = ?", name, version).Scan(&one)
		if err == nil {
			return fail(Conflict, "version %s of %s is already uploaded: raise the version in the toc", version, name)
		} else if err != sql.ErrNoRows {
			return err
		}
		// Only an addon's first version waits for the site owner; once the addon is approved, new versions go out
		// at once. (An upload to a hidden addon can only be the site owner's; the addon stays hidden.)
		vstatus := "pending"
		if isOwner || status == "approved" || status == "hidden" {
			vstatus = "published"
		}
		res, err := tx.Exec("INSERT INTO versions (addon, version, status, file, sha256, size, meta, changelog, uploader_id, "+
			"created) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", name, version, vstatus, nv.File, nv.SHA256, nv.Size,
			pyjson.Dumps(nv.Meta), nv.Changelog, user.ID, NowISO())
		if err != nil {
			return err
		}
		vid, _ = res.LastInsertId()
		if _, err := tx.Exec("UPDATE addons SET updated = ? WHERE name = ?", NowISO(), name); err != nil {
			return err
		}
		if addon != nil && addon.Title == "" && nv.Title != "" {
			if _, err := tx.Exec("UPDATE addons SET title = ? WHERE name = ?", nv.Title, name); err != nil {
				return err
			}
		}
		if err := logEntry(tx, user.ID, "version.upload", fmt.Sprintf("%s %s", name, version),
			pyjson.Obj{{K: "status", V: vstatus}, {K: "sha256", V: nv.SHA256}}); err != nil {
			return err
		}
		if vstatus == "published" {
			return bump(tx)
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	v, err := scanVersion(d.QueryRow("SELECT "+versionCols+" FROM versions v WHERE id = ?", vid))
	if err != nil {
		return nil, nil, err
	}
	a, err := d.Addon(name)
	return v, a, err
}

// Info are the texts of an addon's page an author may change (nil: leave as it is).
type Info struct {
	Title, Description, Homepage, License, Kind *string
}

// UpdateInfo changes an addon's texts; only its author and the site owner may.
func (d *DB) UpdateInfo(user *User, name string, info Info) (*Addon, error) {
	fields := []struct {
		col string
		v   *string
	}{{"title", info.Title}, {"description", info.Description}, {"homepage", info.Homepage}, {"license", info.License},
		{"kind", info.Kind}}
	err := d.Tx(func(tx *sql.Tx) error {
		addon, err := scanAddon(tx.QueryRow("SELECT "+addonCols+" FROM addons a WHERE name = ?", name))
		if err != nil {
			return err
		}
		if addon == nil {
			return fail(NotFound, "no addon named %s", name)
		}
		if addon.OwnerID != user.ID && !user.Owner() {
			return fail(Forbidden, "the addon %s belongs to another author", addon.Name)
		}
		var changed []any
		for _, f := range fields {
			if f.v == nil {
				continue
			}
			if _, err := tx.Exec("UPDATE addons SET "+f.col+" = ?, updated = ? WHERE name = ?", *f.v, NowISO(), addon.Name); err != nil {
				return err
			}
			changed = append(changed, f.col)
		}
		if len(changed) == 0 {
			return nil
		}
		sortStrings(changed)
		if err := logEntry(tx, user.ID, "addon.edit", addon.Name, changed); err != nil {
			return err
		}
		return bump(tx)
	})
	if err != nil {
		return nil, err
	}
	return d.Addon(name)
}

func sortStrings(list []any) {
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && list[j].(string) < list[j-1].(string); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
}

// SetLogo sets an addon's logo (a PNG the caller checked).
func (d *DB) SetLogo(user *User, name string, png []byte) error {
	return d.Tx(func(tx *sql.Tx) error {
		var owner int64
		var real string
		err := tx.QueryRow("SELECT owner_id, name FROM addons WHERE name = ?", name).Scan(&owner, &real)
		if err == sql.ErrNoRows {
			return fail(NotFound, "no addon named %s", name)
		} else if err != nil {
			return err
		}
		if owner != user.ID && !user.Owner() {
			return fail(Forbidden, "the addon %s belongs to another author", real)
		}
		if _, err := tx.Exec("UPDATE addons SET logo = ?, updated = ? WHERE name = ?", png, NowISO(), real); err != nil {
			return err
		}
		if err := logEntry(tx, user.ID, "addon.logo", real, pyjson.Obj{{K: "bytes", V: len(png)}}); err != nil {
			return err
		}
		return bump(tx)
	})
}

// ------------------------------------------------------------------ moderation (the site owner)

var moderated = map[string]string{"approve": "approved", "reject": "rejected", "hide": "hidden", "restore": "approved"}

// Moderate approves, rejects, hides or restores an addon. Approving publishes its waiting versions.
func (d *DB) Moderate(actor int64, name, action, note string) (*Addon, error) {
	status, ok := moderated[action]
	if !ok {
		return nil, fail(NotFound, "no action %s", action)
	}
	err := d.Tx(func(tx *sql.Tx) error {
		var real string
		err := tx.QueryRow("SELECT name FROM addons WHERE name = ?", name).Scan(&real)
		if err == sql.ErrNoRows {
			return fail(NotFound, "no addon named %s", name)
		} else if err != nil {
			return err
		}
		name = real
		if _, err := tx.Exec("UPDATE addons SET status = ?, review_note = ?, updated = ? WHERE name = ?", status, note, NowISO(), name); err != nil {
			return err
		}
		switch action {
		case "approve":
			_, err = tx.Exec("UPDATE versions SET status = 'published' WHERE addon = ? AND status = 'pending'", name)
		case "reject":
			_, err = tx.Exec("UPDATE versions SET status = 'rejected' WHERE addon = ? AND status = 'pending'", name)
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec("INSERT INTO reviews (addon, version_id, reviewer, verdict, note, created) VALUES (?, ?, ?, ?, ?, ?)",
			name, nil, fmt.Sprintf("owner:%d", actor), action, note, NowISO()); err != nil {
			return err
		}
		var detail any
		if note != "" {
			detail = pyjson.Obj{{K: "note", V: note}}
		}
		if err := logEntry(tx, actor, "addon."+action, name, detail); err != nil {
			return err
		}
		return bump(tx)
	})
	if err != nil {
		return nil, err
	}
	return d.Addon(name)
}

// DeleteAddon removes an addon with all its versions and reviews (spam, a name taken in bad faith): its name is
// free again. Returns the removed addon's name; the caller removes its zips.
func (d *DB) DeleteAddon(actor int64, name string) (string, error) {
	err := d.Tx(func(tx *sql.Tx) error {
		var real string
		err := tx.QueryRow("SELECT name FROM addons WHERE name = ?", name).Scan(&real)
		if err == sql.ErrNoRows {
			return fail(NotFound, "no addon named %s", name)
		} else if err != nil {
			return err
		}
		name = real
		for _, q := range []string{"DELETE FROM versions WHERE addon = ?", "DELETE FROM reviews WHERE addon = ?", "DELETE FROM addons WHERE name = ?"} {
			if _, err := tx.Exec(q, name); err != nil {
				return err
			}
		}
		if err := logEntry(tx, actor, "addon.delete", name, nil); err != nil {
			return err
		}
		return bump(tx)
	})
	return name, err
}

// SetVersionStatus hides a version, or shows it again.
func (d *DB) SetVersionStatus(actor int64, name, version string, hidden bool) (*Version, error) {
	var id int64
	err := d.Tx(func(tx *sql.Tx) error {
		v, err := scanVersion(tx.QueryRow("SELECT "+versionCols+" FROM versions v WHERE addon = ? AND version = ?", name, version))
		if err != nil {
			return err
		}
		if v == nil {
			return fail(NotFound, "no version %s of %s", version, name)
		}
		id = v.ID
		status, action := "published", "version.restore"
		if hidden {
			status, action = "hidden", "version.hide"
		}
		if _, err := tx.Exec("UPDATE versions SET status = ? WHERE id = ?", status, v.ID); err != nil {
			return err
		}
		if err := logEntry(tx, actor, action, fmt.Sprintf("%s %s", v.Addon, version), nil); err != nil {
			return err
		}
		return bump(tx)
	})
	if err != nil {
		return nil, err
	}
	return scanVersion(d.QueryRow("SELECT "+versionCols+" FROM versions v WHERE id = ?", id))
}

// AddReview is a reviewer's note on an addon (or one version): the place an automatic (AI) reviewer writes to. It
// changes nothing by itself; the site owner reads it in the queue.
func (d *DB) AddReview(reviewer, name, version, verdict, note string) (int64, error) {
	addon, err := d.Addon(name)
	if err != nil {
		return 0, err
	}
	if addon == nil {
		return 0, fail(NotFound, "no addon named %s", name)
	}
	var vid any
	if version != "" {
		v, err := d.Version(addon.Name, version)
		if err != nil {
			return 0, err
		}
		if v == nil {
			return 0, fail(NotFound, "no version %s of %s", version, addon.Name)
		}
		vid = v.ID
	}
	var rid int64
	err = d.Tx(func(tx *sql.Tx) error {
		res, err := tx.Exec("INSERT INTO reviews (addon, version_id, reviewer, verdict, note, created) VALUES (?, ?, ?, ?, ?, ?)",
			addon.Name, vid, cut(reviewer, 80), cut(verdict, 20), cut(note, 20000), NowISO())
		if err != nil {
			return err
		}
		rid, _ = res.LastInsertId()
		return nil
	})
	return rid, err
}

// AuditEntry is a line of the audit log.
type AuditEntry struct {
	ID        int64   `json:"id"`
	At        string  `json:"at"`
	UserID    *int64  `json:"user_id"`
	Action    string  `json:"action"`
	Target    string  `json:"target"`
	Detail    string  `json:"detail"`
	BattleTag *string `json:"battletag"`
}

// Audit is the newest lines of the audit log.
func (d *DB) Audit(limit int) ([]AuditEntry, error) {
	rows, err := d.Query("SELECT a.id, a.at, a.user_id, a.action, a.target, a.detail, u.battletag FROM audit a "+
		"LEFT JOIN users u ON u.id = a.user_id ORDER BY a.id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AuditEntry{}
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.UserID, &e.Action, &e.Target, &e.Detail, &e.BattleTag); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
