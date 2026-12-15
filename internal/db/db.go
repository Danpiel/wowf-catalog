// Package db is the catalog's own data: accounts, sessions, API tokens, uploaded addons and their versions,
// moderation and the audit log, in one SQLite file (WAL, so the old and the new server of a code switch can both
// use it). The schema is the one the Python server made; an existing wowf.sqlite3 is read as it is.
//
// Everything that changes the catalog's pages bumps a counter (meta.generation); each server reads it every few
// seconds and makes its pages again when it moved.
package db

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	_ "modernc.org/sqlite"
)

// Schema is the database's tables (CREATE IF NOT EXISTS: safe on an existing file).
const Schema = `
CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS users (
    id INTEGER PRIMARY KEY,
    bnet_id TEXT NOT NULL UNIQUE,
    battletag TEXT NOT NULL,
    role TEXT NOT NULL DEFAULT 'user',
    blocked INTEGER NOT NULL DEFAULT 0,
    created TEXT NOT NULL,
    last_login TEXT
);
CREATE TABLE IF NOT EXISTS sessions (
    hash TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    csrf TEXT NOT NULL,
    created TEXT NOT NULL,
    expires TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS oauth_states (
    hash TEXT PRIMARY KEY,
    next TEXT NOT NULL,
    expires TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS tokens (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    hash TEXT NOT NULL UNIQUE,
    name TEXT NOT NULL,
    hint TEXT NOT NULL,
    created TEXT NOT NULL,
    last_used TEXT
);
CREATE TABLE IF NOT EXISTS addons (
    name TEXT PRIMARY KEY COLLATE NOCASE,
    owner_id INTEGER NOT NULL REFERENCES users(id),
    status TEXT NOT NULL,
    kind TEXT NOT NULL DEFAULT 'addon',
    title TEXT NOT NULL DEFAULT '',
    description TEXT NOT NULL DEFAULT '',
    homepage TEXT NOT NULL DEFAULT '',
    license TEXT NOT NULL DEFAULT '',
    logo BLOB,
    review_note TEXT NOT NULL DEFAULT '',
    created TEXT NOT NULL,
    updated TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS versions (
    id INTEGER PRIMARY KEY,
    addon TEXT NOT NULL COLLATE NOCASE REFERENCES addons(name) ON DELETE CASCADE,
    version TEXT NOT NULL COLLATE NOCASE,
    status TEXT NOT NULL,
    file TEXT NOT NULL,
    sha256 TEXT NOT NULL,
    size INTEGER NOT NULL,
    meta TEXT NOT NULL,
    changelog TEXT NOT NULL DEFAULT '',
    uploader_id INTEGER NOT NULL REFERENCES users(id),
    created TEXT NOT NULL,
    UNIQUE (addon, version)
);
CREATE TABLE IF NOT EXISTS reviews (
    id INTEGER PRIMARY KEY,
    addon TEXT NOT NULL COLLATE NOCASE,
    version_id INTEGER,
    reviewer TEXT NOT NULL,
    verdict TEXT NOT NULL,
    note TEXT NOT NULL DEFAULT '',
    created TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS upload_slots (
    hash TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name TEXT NOT NULL DEFAULT '',
    changelog TEXT NOT NULL DEFAULT '',
    expires TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS audit (
    id INTEGER PRIMARY KEY,
    at TEXT NOT NULL,
    user_id INTEGER,
    action TEXT NOT NULL,
    target TEXT NOT NULL DEFAULT '',
    detail TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS oauth_clients (
    id TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    redirect_uris TEXT NOT NULL,
    created TEXT NOT NULL,
    last_used TEXT
);
CREATE TABLE IF NOT EXISTS oauth_codes (
    hash TEXT PRIMARY KEY,
    client_id TEXT NOT NULL,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    redirect_uri TEXT NOT NULL,
    challenge TEXT NOT NULL,
    resource TEXT NOT NULL DEFAULT '',
    expires TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS grants (
    id INTEGER PRIMARY KEY,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    client_id TEXT NOT NULL,
    name TEXT NOT NULL,
    resource TEXT NOT NULL DEFAULT '',
    created TEXT NOT NULL,
    last_used TEXT
);
CREATE TABLE IF NOT EXISTS grant_tokens (
    hash TEXT PRIMARY KEY,
    grant_id INTEGER NOT NULL REFERENCES grants(id) ON DELETE CASCADE,
    kind TEXT NOT NULL,
    expires TEXT NOT NULL,
    used TEXT
);
CREATE INDEX IF NOT EXISTS versions_addon ON versions (addon, created);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions (user_id);
CREATE INDEX IF NOT EXISTS reviews_addon ON reviews (addon, created);
CREATE INDEX IF NOT EXISTS grants_user ON grants (user_id);
CREATE INDEX IF NOT EXISTS grant_tokens_grant ON grant_tokens (grant_id);
`

// addons.status: pending (first version waits for the site owner), approved, rejected, hidden (taken down)
// versions.status: published, pending (its addon waits), rejected, hidden
// The MCP clients that sign in have oauth_clients, oauth_codes, grants and grant_tokens (oauth.go).

// Kind says what went wrong with a change (the API's status follows from it).
type Kind int

const (
	NotFound  Kind = iota + 1 // no such addon, version, user...
	Forbidden                 // it belongs to someone else
	Conflict                  // it exists already
	Limit                     // too many
)

// Error is a refused change; Msg tells the caller why.
type Error struct {
	Kind Kind
	Msg  string
}

func (e *Error) Error() string { return e.Msg }

func fail(kind Kind, format string, a ...any) error { return &Error{kind, fmt.Sprintf(format, a...)} }

// IsKind reports whether err is an Error of that kind.
func IsKind(err error, kind Kind) bool {
	var e *Error
	return errors.As(err, &e) && e.Kind == kind
}

// Now is the time now in UTC, to the second.
func Now() time.Time { return time.Now().UTC().Truncate(time.Second) }

// ISO is a time as the database keeps it: 2026-12-14T10:00:00Z.
func ISO(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05Z") }

// NowISO is ISO(Now()).
func NowISO() string { return ISO(Now()) }

func later(seconds int) string { return ISO(Now().Add(time.Duration(seconds) * time.Second)) }

// Digest is what the database keeps of a secret token: its SHA-256, never the token.
func Digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// RandomToken is n random bytes in URL-safe base64 (Python's secrets.token_urlsafe(n)).
func RandomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return base64.RawURLEncoding.EncodeToString(b)
}

// NewToken is a secret token with a prefix (fa_ for API keys, up_ for upload addresses).
func NewToken(prefix string) string { return prefix + RandomToken(32) }

// DB is one SQLite file.
type DB struct {
	*sql.DB
	Path string
}

// Open opens (and, the first time, makes) the database at path.
func Open(path string) (*DB, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	q := url.Values{}
	for _, p := range []string{"busy_timeout(15000)", "journal_mode(WAL)", "foreign_keys(1)", "synchronous(NORMAL)"} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate") // (BEGIN IMMEDIATE: two writers wait for each other instead of failing)
	sqldb, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?"+q.Encode())
	if err != nil {
		return nil, err
	}
	sqldb.SetMaxOpenConns(8)
	sqldb.SetConnMaxIdleTime(5 * time.Minute)
	d := &DB{DB: sqldb, Path: path}
	if _, err := d.Exec(Schema); err != nil {
		sqldb.Close()
		return nil, err
	}
	if _, err := d.Exec("INSERT OR IGNORE INTO meta (key, value) VALUES ('generation', '0')"); err != nil {
		sqldb.Close()
		return nil, err
	}
	return d, nil
}

// Tx runs f in a write transaction; an error from f rolls it back.
func (d *DB) Tx(f func(tx *sql.Tx) error) error {
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// Generation is the pages' counter.
func (d *DB) Generation() (int64, error) {
	var v string
	err := d.QueryRow("SELECT value FROM meta WHERE key = 'generation'").Scan(&v)
	if err == sql.ErrNoRows {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	n, _ := strconv.ParseInt(v, 10, 64)
	return n, nil
}

func bump(tx *sql.Tx) error {
	_, err := tx.Exec("UPDATE meta SET value = CAST(value AS INTEGER) + 1 WHERE key = 'generation'")
	return err
}

// logEntry adds a line to the audit log; detail is a string or something JSON shows.
func logEntry(tx *sql.Tx, userID any, action, target string, detail any) error {
	d := ""
	switch x := detail.(type) {
	case nil:
	case string:
		d = x
	default:
		d = pyjson.Dumps(x)
	}
	_, err := tx.Exec("INSERT INTO audit (at, user_id, action, target, detail) VALUES (?, ?, ?, ?, ?)", NowISO(), userID, action, target, d)
	return err
}

// ------------------------------------------------------------------ users

// User is an account.
type User struct {
	ID        int64   `json:"id"`
	BnetID    string  `json:"bnet_id"`
	BattleTag string  `json:"battletag"`
	Role      string  `json:"role"`
	Blocked   bool    `json:"blocked"`
	Created   string  `json:"created"`
	LastLogin *string `json:"last_login"`
}

// Owner reports whether the user is the site owner.
func (u *User) Owner() bool { return u != nil && u.Role == "owner" }

const userCols = "u.id, u.bnet_id, u.battletag, u.role, u.blocked, u.created, u.last_login"

type scanner interface{ Scan(dest ...any) error }

func scanUser(row scanner, extra ...any) (*User, error) {
	var u User
	var blocked int64
	dest := append([]any{&u.ID, &u.BnetID, &u.BattleTag, &u.Role, &blocked, &u.Created, &u.LastLogin}, extra...)
	if err := row.Scan(dest...); err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, err
	}
	u.Blocked = blocked != 0
	return &u, nil
}

// Login is the user with this Battle.net account, made on the first sign-in; owner makes them the site owner (and
// a sign-in without it takes the role away).
func (d *DB) Login(bnetID, battletag string, owner bool) (*User, error) {
	var uid int64
	err := d.Tx(func(tx *sql.Tx) error {
		u, err := scanUser(tx.QueryRow("SELECT "+userCols+" FROM users u WHERE bnet_id = ?", bnetID))
		if err != nil {
			return err
		}
		if u == nil {
			role := "user"
			if owner {
				role = "owner"
			}
			res, err := tx.Exec("INSERT INTO users (bnet_id, battletag, role, created, last_login) VALUES (?, ?, ?, ?, ?)",
				bnetID, battletag, role, NowISO(), NowISO())
			if err != nil {
				return err
			}
			uid, _ = res.LastInsertId()
			return logEntry(tx, uid, "user.create", battletag, pyjson.Obj{{K: "owner", V: owner}})
		}
		uid = u.ID
		role := u.Role
		if owner {
			role = "owner"
		} else if u.Role == "owner" {
			role = "user"
		}
		if _, err := tx.Exec("UPDATE users SET battletag = ?, role = ?, last_login = ? WHERE id = ?", battletag, role, NowISO(), uid); err != nil {
			return err
		}
		if role != u.Role {
			return logEntry(tx, uid, "user.role", battletag, pyjson.Obj{{K: "role", V: role}})
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return d.User(uid)
}

// User is the user with that id, nil for none.
func (d *DB) User(id int64) (*User, error) {
	return scanUser(d.QueryRow("SELECT "+userCols+" FROM users u WHERE id = ?", id))
}

// FindUser is a user by id, Battle.net account id or BattleTag (any case).
func (d *DB) FindUser(key string) (*User, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, nil
	}
	if isDigits(key) {
		if id, err := strconv.ParseInt(key, 10, 64); err == nil {
			if u, err := d.User(id); u != nil || err != nil {
				return u, err
			}
		}
		if u, err := scanUser(d.QueryRow("SELECT "+userCols+" FROM users u WHERE bnet_id = ?", key)); u != nil || err != nil {
			return u, err
		}
	}
	return scanUser(d.QueryRow("SELECT "+userCols+" FROM users u WHERE battletag = ? COLLATE NOCASE", key))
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

// SetBlocked blocks (or unblocks) a user: a blocked one can't sign in or upload, and their addons leave the
// catalog.
func (d *DB) SetBlocked(actor, uid int64, blocked bool) (bool, error) {
	var changed int64
	err := d.Tx(func(tx *sql.Tx) error {
		res, err := tx.Exec("UPDATE users SET blocked = ? WHERE id = ? AND role != 'owner'", boolInt(blocked), uid)
		if err != nil {
			return err
		}
		changed, _ = res.RowsAffected()
		if changed == 0 {
			return nil
		}
		if blocked {
			for _, t := range []string{"sessions", "tokens", "upload_slots", "grants"} {
				if _, err := tx.Exec("DELETE FROM "+t+" WHERE user_id = ?", uid); err != nil {
					return err
				}
			}
		}
		action := "user.unblock"
		if blocked {
			action = "user.block"
		}
		if err := logEntry(tx, actor, action, strconv.FormatInt(uid, 10), nil); err != nil {
			return err
		}
		return bump(tx)
	})
	return changed > 0, err
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// UserCount is a user with the number of their addons (the site owner's page).
type UserCount struct {
	User
	Addons int `json:"addons"`
}

// Users are the newest accounts first.
func (d *DB) Users(limit int) ([]UserCount, error) {
	rows, err := d.Query("SELECT "+userCols+", (SELECT COUNT(*) FROM addons a WHERE a.owner_id = u.id) FROM users u ORDER BY u.id DESC LIMIT ?", limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []UserCount
	for rows.Next() {
		var n int
		u, err := scanUser(rows, &n)
		if err != nil {
			return nil, err
		}
		out = append(out, UserCount{*u, n})
	}
	return out, rows.Err()
}

// ------------------------------------------------------------------ sessions

// NewSession is a session cookie's token for the user (its hash and a CSRF token are kept).
func (d *DB) NewSession(uid int64, days int) (string, error) {
	token, csrf := NewToken(""), RandomToken(24)
	err := d.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM sessions WHERE expires < ?", NowISO()); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO sessions (hash, user_id, csrf, created, expires) VALUES (?, ?, ?, ?, ?)",
			Digest(token), uid, csrf, NowISO(), later(days*86400))
		return err
	})
	return token, err
}

// Session is the user and CSRF token of a session cookie's token, or nil.
func (d *DB) Session(token string) (*User, string, error) {
	if token == "" || len(token) > 200 {
		return nil, "", nil
	}
	var csrf, expires string
	u, err := scanUser(d.QueryRow("SELECT "+userCols+", s.csrf, s.expires FROM sessions s JOIN users u ON u.id = s.user_id WHERE s.hash = ?",
		Digest(token)), &csrf, &expires)
	if err != nil || u == nil || expires < NowISO() || u.Blocked {
		return nil, "", err
	}
	return u, csrf, nil
}

// EndSession signs a session out.
func (d *DB) EndSession(token string) error {
	return d.Tx(func(tx *sql.Tx) error {
		_, err := tx.Exec("DELETE FROM sessions WHERE hash = ?", Digest(token))
		return err
	})
}

// MaxStates are the sign-ins started in the last ten minutes (anyone can start one).
const MaxStates = 5000

// NewState is the state of a Battle.net sign-in that started at nextPath.
func (d *DB) NewState(nextPath string) (string, error) {
	state := RandomToken(24)
	err := d.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM oauth_states WHERE expires < ?", NowISO()); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow("SELECT COUNT(*) FROM oauth_states").Scan(&n); err != nil {
			return err
		}
		if n >= MaxStates {
			return fail(Limit, "too many sign-ins at once")
		}
		_, err := tx.Exec("INSERT INTO oauth_states (hash, next, expires) VALUES (?, ?, ?)", Digest(state), nextPath, later(600))
		return err
	})
	return state, err
}

// TakeState is the path a sign-in started from, once, for a state that is known and not expired; ok false else.
func (d *DB) TakeState(state string) (string, bool, error) {
	if state == "" || len(state) > 200 {
		return "", false, nil
	}
	var next, expires string
	found := false
	err := d.Tx(func(tx *sql.Tx) error {
		err := tx.QueryRow("SELECT next, expires FROM oauth_states WHERE hash = ?", Digest(state)).Scan(&next, &expires)
		if err == nil {
			found = true
		} else if err != sql.ErrNoRows {
			return err
		}
		_, err = tx.Exec("DELETE FROM oauth_states WHERE hash = ?", Digest(state))
		return err
	})
	if err != nil || !found || expires < NowISO() {
		return "", false, err
	}
	return next, true, nil
}

// ------------------------------------------------------------------ API tokens

// MaxTokens is how many API keys one account may have.
const MaxTokens = 10

// NewAPIToken is a new personal API key and its id. The key is shown once; only its hash is kept.
func (d *DB) NewAPIToken(uid int64, name string) (string, int64, error) {
	token := NewToken("fa_")
	name = cut(name, 60)
	stored := name
	if stored == "" {
		stored = "token"
	}
	var tid int64
	err := d.Tx(func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRow("SELECT COUNT(*) FROM tokens WHERE user_id = ?", uid).Scan(&n); err != nil {
			return err
		}
		if n >= MaxTokens {
			return fail(Limit, "too many tokens")
		}
		res, err := tx.Exec("INSERT INTO tokens (user_id, hash, name, hint, created) VALUES (?, ?, ?, ?, ?)",
			uid, Digest(token), stored, token[:7]+"…"+token[len(token)-4:], NowISO())
		if err != nil {
			return err
		}
		tid, _ = res.LastInsertId()
		return logEntry(tx, uid, "token.create", strconv.FormatInt(tid, 10), pyjson.Obj{{K: "name", V: name}})
	})
	return token, tid, err
}

// cut is s cut to n characters.
func cut(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

// Cut is s cut to n characters (Python's s[:n]).
func Cut(s string, n int) string { return cut(s, n) }

// TokenUser is the user of an API key, nil for a wrong, revoked or blocked one.
func (d *DB) TokenUser(token string) (*User, error) {
	if token == "" || !strings.HasPrefix(token, "fa_") || len(token) > 200 {
		return nil, nil
	}
	var tid int64
	var lastUsed *string
	u, err := scanUser(d.QueryRow("SELECT "+userCols+", t.id, t.last_used FROM tokens t JOIN users u ON u.id = t.user_id WHERE t.hash = ?",
		Digest(token)), &tid, &lastUsed)
	if err != nil || u == nil || u.Blocked {
		return nil, err
	}
	now := NowISO()
	if lu := deref(lastUsed); len(lu) < 13 || lu[:13] != now[:13] { // (once an hour is enough)
		d.Tx(func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE tokens SET last_used = ? WHERE id = ?", now, tid)
			return err
		})
	}
	return u, nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// Token is an API key as its owner sees it: never the key itself.
type Token struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Hint     string  `json:"hint"`
	Created  string  `json:"created"`
	LastUsed *string `json:"last_used"`
}

// APITokens are a user's keys.
func (d *DB) APITokens(uid int64) ([]Token, error) {
	rows, err := d.Query("SELECT id, name, hint, created, last_used FROM tokens WHERE user_id = ? ORDER BY id", uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Token{}
	for rows.Next() {
		var t Token
		if err := rows.Scan(&t.ID, &t.Name, &t.Hint, &t.Created, &t.LastUsed); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// RevokeToken removes one of the user's keys; false when they have none of that id.
func (d *DB) RevokeToken(uid, tid int64) (bool, error) {
	var n int64
	err := d.Tx(func(tx *sql.Tx) error {
		res, err := tx.Exec("DELETE FROM tokens WHERE id = ? AND user_id = ?", tid, uid)
		if err != nil {
			return err
		}
		n, _ = res.RowsAffected()
		if n > 0 {
			return logEntry(tx, uid, "token.revoke", strconv.FormatInt(tid, 10), nil)
		}
		return nil
	})
	return n > 0, err
}

// ------------------------------------------------------------------ upload slots (one-time upload addresses)

// NewSlot is a one-time upload address's token, good for seconds.
func (d *DB) NewSlot(uid int64, name, changelog string, seconds int) (string, error) {
	token := NewToken("up_")
	err := d.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM upload_slots WHERE expires < ?", NowISO()); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO upload_slots (hash, user_id, name, changelog, expires) VALUES (?, ?, ?, ?, ?)",
			Digest(token), uid, name, changelog, later(seconds))
		return err
	})
	return token, err
}

// Slot is what a one-time upload address was made for.
type Slot struct {
	User            *User
	Name, Changelog string
}

// TakeSlot is the slot of a token, once; nil for an unknown, used or expired one.
func (d *DB) TakeSlot(token string) (*Slot, error) {
	if token == "" || len(token) > 200 {
		return nil, nil
	}
	var uid int64
	var name, changelog, expires string
	found := false
	err := d.Tx(func(tx *sql.Tx) error {
		err := tx.QueryRow("SELECT user_id, name, changelog, expires FROM upload_slots WHERE hash = ?", Digest(token)).
			Scan(&uid, &name, &changelog, &expires)
		if err == nil {
			found = true
		} else if err != sql.ErrNoRows {
			return err
		}
		_, err = tx.Exec("DELETE FROM upload_slots WHERE hash = ?", Digest(token))
		return err
	})
	if err != nil || !found || expires < NowISO() {
		return nil, err
	}
	u, err := d.User(uid)
	if err != nil || u == nil || u.Blocked {
		return nil, err
	}
	return &Slot{User: u, Name: name, Changelog: changelog}, nil
}
