package tests

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/uploads"
	"github.com/Danpiel/wowf-catalog/tests/fixture"
)

// dropNulls removes the keys whose value is null (the Python records write some that Go leaves out).
func dropNulls(v any) any {
	switch x := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, val := range x {
			if val != nil {
				out[k] = dropNulls(val)
			}
		}
		return out
	case []any:
		for i := range x {
			x[i] = dropNulls(x[i])
		}
	}
	return v
}

// TestPythonDatabase: the Go server reads the database the Python server wrote, as it is (the live one).
func TestPythonDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wowf.sqlite3")
	if err := os.WriteFile(path, fixture.PythonDB, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := db.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	var made struct {
		Session, Key, State, Slot, Meta string
		Records                         []any
		Generation                      int64
	}
	if err := json.Unmarshal(fixture.PythonMade, &made); err != nil {
		t.Fatal(err)
	}

	// the API key signs its author in; the session, sign-in state and upload slot are kept as the same digests
	u, err := d.TokenUser(made.Key)
	if err != nil || u == nil {
		t.Fatalf("the key: %v %v", u, err)
	}
	equal(t, u.BattleTag, "Author#2222")
	for table, token := range map[string]string{"sessions": made.Session, "oauth_states": made.State, "upload_slots": made.Slot} {
		var n int
		if err := d.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE hash = ?", db.Digest(token)).Scan(&n); err != nil {
			t.Fatal(err)
		}
		equal(t, n, 1, table)
	}
	owner, _ := d.FindUser("boss#1111")
	equal(t, owner.Owner(), true)

	// the catalog records of the published uploads are the ones the Python server made
	gen, _ := d.Generation()
	equal(t, gen, made.Generation)
	published, err := d.Published()
	if err != nil {
		t.Fatal(err)
	}
	var records []any
	for _, p := range published {
		records = append(records, generic(t, uploads.Record(p.Addon, p.Version, "https://foreveraddons.danpiel.net")))
	}
	if got, want := dropNulls(records), dropNulls(made.Records); !reflect.DeepEqual(got, want) {
		t.Errorf("records:\n got %s\nwant %s", jsonText(t, got), jsonText(t, want))
	}
	v, err := d.Version("PyAddon", "1.1")
	if err != nil || v == nil {
		t.Fatal("no PyAddon 1.1")
	}
	equal(t, v.Meta, made.Meta)

	// the queue, the reviews, the audit log
	queue, err := d.Queue()
	if err != nil {
		t.Fatal(err)
	}
	equal(t, len(queue), 1)
	equal(t, queue[0].Addon.Name, "PyWaiting")
	equal(t, queue[0].Reviews[0].Reviewer, "ai:x")
	audit, err := d.Audit(100)
	if err != nil || len(audit) == 0 {
		t.Fatalf("audit: %v", err)
	}

	// and it can go on writing to it
	a2, _ := d.FindUser("Author#2222")
	if _, err := d.UpdateInfo(a2, "pyaddon", db.Info{Title: ptr("Changed")}); err != nil {
		t.Fatal(err)
	}
	var title string
	d.QueryRow("SELECT title FROM addons WHERE name = 'PyAddon'").Scan(&title)
	equal(t, title, "Changed")
	var mode string
	d.QueryRow("PRAGMA journal_mode").Scan(&mode)
	equal(t, mode, "wal")
}

func ptr(s string) *string { return &s }
