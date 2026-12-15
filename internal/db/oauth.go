package db

import (
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/Danpiel/wowf-catalog/internal/pyjson"
)

// MCP clients that sign in (OAuth, internal/portal/oauth.go): a client registers itself (oauth_clients), gets a
// one-time code for the account that allowed it (oauth_codes) and trades it for a grant, the sign-in /account
// lists, with its access tokens (fao_, an hour) and refresh tokens (far_, each works once and gives the next pair).

const (
	MaxClients    = 10000 // registered clients (anyone can register one); those unused for ClientDays go
	ClientDays    = 90
	MaxGrants     = 20 // signed-in clients per account; the one unused longest goes first
	AccessSeconds = 3600
	RefreshDays   = 90  // each refresh gives a new refresh token: a client in use stays signed in
	RefreshGrace  = 120 // seconds a used refresh token still works (two copies of a client refreshing at once)
	ReuseDays     = 7   // how long a used refresh token is kept to notice it coming back (a copied token)
)

// Ago is the ISO time seconds ago.
func Ago(seconds int) string { return ISO(Now().Add(-time.Duration(seconds) * time.Second)) }

// Client is a registered MCP client.
type Client struct {
	ID           string
	Name         string
	RedirectURIs []string
	Created      string
	LastUsed     *string
}

// RegisterClient registers a client (RFC 7591): its client_id. A Limit error when there are too many.
func (d *DB) RegisterClient(name string, redirectURIs []string) (string, error) {
	cid := RandomToken(18)
	uris := make([]any, len(redirectURIs))
	for i, u := range redirectURIs {
		uris[i] = u
	}
	err := d.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM oauth_clients WHERE COALESCE(last_used, created) < ? AND NOT EXISTS "+
			"(SELECT 1 FROM grants g WHERE g.client_id = oauth_clients.id)", Ago(ClientDays*86400)); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow("SELECT COUNT(*) FROM oauth_clients").Scan(&n); err != nil {
			return err
		}
		if n >= MaxClients {
			return fail(Limit, "too many clients")
		}
		_, err := tx.Exec("INSERT INTO oauth_clients (id, name, redirect_uris, created) VALUES (?, ?, ?, ?)",
			cid, name, pyjson.Dumps(uris), NowISO())
		return err
	})
	if err != nil {
		return "", err
	}
	return cid, nil
}

// Client is a registered client, nil for an unknown one.
func (d *DB) Client(cid string) (*Client, error) {
	if cid == "" || len(cid) > 100 {
		return nil, nil
	}
	var c Client
	var uris string
	err := d.QueryRow("SELECT id, name, redirect_uris, created, last_used FROM oauth_clients WHERE id = ?", cid).
		Scan(&c.ID, &c.Name, &uris, &c.Created, &c.LastUsed)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(uris), &c.RedirectURIs); err != nil {
		return nil, err
	}
	return &c, nil
}

// NewCode is a one-time authorization code for the account that allowed the client; it works for ten minutes.
func (d *DB) NewCode(uid int64, cid, redirectURI, challenge, resource string) (string, error) {
	code := NewToken("")
	err := d.Tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM oauth_codes WHERE expires < ?", NowISO()); err != nil {
			return err
		}
		_, err := tx.Exec("INSERT INTO oauth_codes (hash, client_id, user_id, redirect_uri, challenge, resource, expires) "+
			"VALUES (?, ?, ?, ?, ?, ?, ?)", Digest(code), cid, uid, redirectURI, challenge, resource, later(600))
		return err
	})
	if err != nil {
		return "", err
	}
	return code, nil
}

// Code is what an authorization code stands for.
type Code struct {
	ClientID, RedirectURI, Challenge, Resource, Expires string
	UserID                                              int64
}

// TakeCode is the code's row, once; nil for an unknown, used or expired code.
func (d *DB) TakeCode(code string) (*Code, error) {
	if code == "" || len(code) > 200 {
		return nil, nil
	}
	var c *Code
	err := d.Tx(func(tx *sql.Tx) error {
		var row Code
		err := tx.QueryRow("SELECT client_id, user_id, redirect_uri, challenge, resource, expires FROM oauth_codes "+
			"WHERE hash = ?", Digest(code)).Scan(&row.ClientID, &row.UserID, &row.RedirectURI, &row.Challenge,
			&row.Resource, &row.Expires)
		if err == nil {
			c = &row
		} else if err != sql.ErrNoRows {
			return err
		}
		_, err = tx.Exec("DELETE FROM oauth_codes WHERE hash = ?", Digest(code))
		return err
	})
	if err != nil || c == nil || c.Expires < NowISO() {
		return nil, err
	}
	return c, nil
}

func cleanGrants(tx *sql.Tx) error {
	if _, err := tx.Exec("DELETE FROM grant_tokens WHERE expires < ? OR (used IS NOT NULL AND used < ?)",
		NowISO(), Ago(ReuseDays*86400)); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM grants WHERE NOT EXISTS (SELECT 1 FROM grant_tokens t WHERE t.grant_id = grants.id " +
		"AND t.kind = 'refresh' AND t.used IS NULL)")
	return err
}

// issue makes a grant's next access and refresh tokens: the token endpoint's answer.
func issue(tx *sql.Tx, gid int64) (pyjson.Obj, error) {
	access, refresh := NewToken("fao_"), NewToken("far_")
	if _, err := tx.Exec("INSERT INTO grant_tokens (hash, grant_id, kind, expires) VALUES (?, ?, 'access', ?)",
		Digest(access), gid, later(AccessSeconds)); err != nil {
		return nil, err
	}
	if _, err := tx.Exec("INSERT INTO grant_tokens (hash, grant_id, kind, expires) VALUES (?, ?, 'refresh', ?)",
		Digest(refresh), gid, later(RefreshDays*86400)); err != nil {
		return nil, err
	}
	return pyjson.Obj{{K: "access_token", V: access}, {K: "token_type", V: "Bearer"}, {K: "expires_in", V: AccessSeconds},
		{K: "refresh_token", V: refresh}}, nil
}

// NewGrant signs the client in for the account: its first access and refresh tokens. A client that signs in again
// replaces its earlier sign-in.
func (d *DB) NewGrant(uid int64, client *Client, resource string) (pyjson.Obj, error) {
	var tokens pyjson.Obj
	err := d.Tx(func(tx *sql.Tx) error {
		if err := cleanGrants(tx); err != nil {
			return err
		}
		if _, err := tx.Exec("DELETE FROM grants WHERE user_id = ? AND client_id = ?", uid, client.ID); err != nil {
			return err
		}
		rows, err := tx.Query("SELECT id FROM grants WHERE user_id = ? ORDER BY COALESCE(last_used, created) DESC, id DESC", uid)
		if err != nil {
			return err
		}
		var old []int64
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			old = append(old, id)
		}
		rows.Close()
		for i, id := range old {
			if i >= MaxGrants-1 {
				if _, err := tx.Exec("DELETE FROM grants WHERE id = ?", id); err != nil {
					return err
				}
			}
		}
		now := NowISO()
		res, err := tx.Exec("INSERT INTO grants (user_id, client_id, name, resource, created, last_used) VALUES (?, ?, ?, ?, ?, ?)",
			uid, client.ID, client.Name, resource, now, now)
		if err != nil {
			return err
		}
		gid, _ := res.LastInsertId()
		if _, err := tx.Exec("UPDATE oauth_clients SET last_used = ? WHERE id = ?", now, client.ID); err != nil {
			return err
		}
		if err := logEntry(tx, uid, "grant.create", strconv.FormatInt(gid, 10), pyjson.Obj{{K: "client", V: client.Name}}); err != nil {
			return err
		}
		tokens, err = issue(tx, gid)
		return err
	})
	return tokens, err
}

// RefreshGrant is new access and refresh tokens for a refresh token of the client cid. A refresh token works once;
// within RefreshGrace seconds of its first use it works again (two copies of a client refreshing at once). Used
// again later, it was copied: the whole sign-in is revoked. A refused token is a NotFound error saying why.
func (d *DB) RefreshGrant(token, cid string) (pyjson.Obj, error) {
	if token == "" || !strings.HasPrefix(token, "far_") || len(token) > 200 {
		return nil, fail(NotFound, "unknown refresh token")
	}
	var tokens pyjson.Obj
	revoked := false
	err := d.Tx(func(tx *sql.Tx) error {
		var hash, expires, clientID string
		var used *string
		var gid, uid, blocked int64
		err := tx.QueryRow("SELECT t.hash, t.grant_id, t.expires, t.used, g.user_id, g.client_id, u.blocked "+
			"FROM grant_tokens t JOIN grants g ON g.id = t.grant_id JOIN users u ON u.id = g.user_id "+
			"WHERE t.hash = ? AND t.kind = 'refresh'", Digest(token)).Scan(&hash, &gid, &expires, &used, &uid, &clientID, &blocked)
		if err == sql.ErrNoRows || (err == nil && (expires < NowISO() || blocked != 0 || clientID != cid)) {
			return fail(NotFound, "unknown, expired or revoked refresh token")
		}
		if err != nil {
			return err
		}
		if used != nil && *used < Ago(RefreshGrace) {
			if _, err := tx.Exec("DELETE FROM grants WHERE id = ?", gid); err != nil {
				return err
			}
			revoked = true
			return logEntry(tx, uid, "grant.reuse", strconv.FormatInt(gid, 10), nil)
		}
		now := NowISO()
		if used == nil {
			if _, err := tx.Exec("UPDATE grant_tokens SET used = ? WHERE hash = ?", now, hash); err != nil {
				return err
			}
		}
		if _, err := tx.Exec("UPDATE grants SET last_used = ? WHERE id = ?", now, gid); err != nil {
			return err
		}
		if _, err := tx.Exec("UPDATE oauth_clients SET last_used = ? WHERE id = ?", now, cid); err != nil {
			return err
		}
		if tokens, err = issue(tx, gid); err != nil {
			return err
		}
		return cleanGrants(tx)
	})
	if err != nil {
		return nil, err
	}
	if revoked {
		return nil, fail(NotFound, "this refresh token was used already: the sign-in is revoked, sign in again")
	}
	return tokens, nil
}

// GrantUser is the account of an access token that is known and not expired; else nil.
func (d *DB) GrantUser(token string) (*User, error) {
	if token == "" || !strings.HasPrefix(token, "fao_") || len(token) > 200 {
		return nil, nil
	}
	var expires string
	var gid int64
	var grantUsed *string
	u, err := scanUser(d.QueryRow("SELECT "+userCols+", t.expires, g.id, g.last_used FROM grant_tokens t "+
		"JOIN grants g ON g.id = t.grant_id JOIN users u ON u.id = g.user_id WHERE t.hash = ? AND t.kind = 'access'",
		Digest(token)), &expires, &gid, &grantUsed)
	if err != nil || u == nil || expires < NowISO() || u.Blocked {
		return nil, err
	}
	now := NowISO()
	if lu := deref(grantUsed); len(lu) < 13 || lu[:13] != now[:13] { // (once an hour is enough)
		d.Tx(func(tx *sql.Tx) error {
			_, err := tx.Exec("UPDATE grants SET last_used = ? WHERE id = ?", now, gid)
			return err
		})
	}
	return u, nil
}

// Grant is a signed-in client as /account lists it.
type Grant struct {
	ID       int64   `json:"id"`
	Name     string  `json:"name"`
	Created  string  `json:"created"`
	LastUsed *string `json:"last_used"`
}

// GrantsOf is the account's signed-in clients.
func (d *DB) GrantsOf(uid int64) ([]Grant, error) {
	rows, err := d.Query("SELECT g.id, g.name, g.created, g.last_used FROM grants g WHERE g.user_id = ? AND EXISTS "+
		"(SELECT 1 FROM grant_tokens t WHERE t.grant_id = g.id AND t.kind = 'refresh' AND t.used IS NULL AND "+
		"t.expires > ?) ORDER BY g.id", uid, NowISO())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Grant
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.ID, &g.Name, &g.Created, &g.LastUsed); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// RevokeGrant ends one of the account's sign-ins (Disconnect on /account).
func (d *DB) RevokeGrant(uid, gid int64) (bool, error) {
	var ok bool
	err := d.Tx(func(tx *sql.Tx) error {
		res, err := tx.Exec("DELETE FROM grants WHERE id = ? AND user_id = ?", gid, uid)
		if err != nil {
			return err
		}
		n, _ := res.RowsAffected()
		if ok = n > 0; ok {
			return logEntry(tx, uid, "grant.revoke", strconv.FormatInt(gid, 10), nil)
		}
		return nil
	})
	return ok, err
}

// RevokeByToken ends the sign-in an access or refresh token belongs to (RFC 7009, the client signing out); cid ""
// is any client.
func (d *DB) RevokeByToken(token, cid string) (bool, error) {
	if token == "" || len(token) > 200 {
		return false, nil
	}
	var ok bool
	err := d.Tx(func(tx *sql.Tx) error {
		var gid, uid int64
		var clientID string
		err := tx.QueryRow("SELECT g.id, g.user_id, g.client_id FROM grant_tokens t JOIN grants g ON g.id = t.grant_id "+
			"WHERE t.hash = ?", Digest(token)).Scan(&gid, &uid, &clientID)
		if err == sql.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if cid != "" && cid != clientID {
			return nil
		}
		if _, err := tx.Exec("DELETE FROM grants WHERE id = ?", gid); err != nil {
			return err
		}
		ok = true
		return logEntry(tx, uid, "grant.revoke", strconv.FormatInt(gid, 10), pyjson.Obj{{K: "by", V: "client"}})
	})
	return ok, err
}

// ------------------------------------------------------------------ the catalog's addons

// Entry is an addon of catalog.json: its name and kind ("addon" when empty).
type Entry struct{ Name, Kind string }

// Owners are the site owner accounts that are not blocked, oldest first.
func (d *DB) Owners() ([]*User, error) {
	rows, err := d.Query("SELECT " + userCols + " FROM users u WHERE role = 'owner' AND blocked = 0 ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// Claim makes the site owner uid the author of the catalog.json addons that have no record yet (their names belong
// to the site owner anyway), so they are among the owner's addons on /account and in my_addons. Returns the names
// it claimed.
func (d *DB) Claim(uid int64, entries []Entry) ([]string, error) {
	var claimed []string
	err := d.Tx(func(tx *sql.Tx) error {
		claimed = nil
		now := NowISO()
		for _, e := range entries {
			var one int
			err := tx.QueryRow("SELECT 1 FROM addons WHERE name = ?", e.Name).Scan(&one)
			if err == nil {
				continue
			}
			if err != sql.ErrNoRows {
				return err
			}
			kind := e.Kind
			if kind == "" {
				kind = "addon"
			}
			if _, err := tx.Exec("INSERT INTO addons (name, owner_id, status, kind, created, updated) "+
				"VALUES (?, ?, 'approved', ?, ?, ?)", e.Name, uid, kind, now, now); err != nil {
				return err
			}
			claimed = append(claimed, e.Name)
		}
		if len(claimed) > 0 {
			return logEntry(tx, uid, "addon.claim", strings.Join(claimed, ", "), nil)
		}
		return nil
	})
	return claimed, err
}
