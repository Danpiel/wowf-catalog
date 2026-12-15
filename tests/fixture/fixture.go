// Package fixture is the offline tests' snapshot: three GitHub-tracked addons as GitHub had them (READMEs cut
// short), one addon its author uploaded (QuestPins) and the program's newest release (fa_release). It is built
// into the test binaries, so they run anywhere (the launcher runs them inside the live pod).
package fixture

import (
	_ "embed"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
)

//go:embed snapshot.json
var raw []byte

// Snapshot is a fresh copy of the fixture's snapshot.
func Snapshot() *catalog.Snapshot { return catalog.ParseSnapshot(raw) }

// PythonDB is a wowf.sqlite3 the Python server wrote (pythondb/make.py), and PythonMade what it made there: the
// test keys, the catalog records it gave the published uploads, a version's meta.
var (
	//go:embed pythondb/wowf.sqlite3
	PythonDB []byte
	//go:embed pythondb/made.json
	PythonMade []byte
)
