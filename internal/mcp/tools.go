package mcp

import (
	_ "embed"
	"encoding/json"
)

//go:embed tools.json
var toolsJSON []byte

var (
	readTools []any
	// WriteTools need an author's sign-in; OwnerTools are the site owner's.
	WriteTools, OwnerTools []any
	writeNames             = map[string]bool{}
	// OwnerNames are the names of OwnerTools.
	OwnerNames = map[string]bool{}
)

func init() {
	var t struct {
		Read, Write, Owner []json.RawMessage
	}
	if err := json.Unmarshal(toolsJSON, &t); err != nil {
		panic("mcp: tools.json: " + err.Error())
	}
	add := func(list []json.RawMessage, names map[string]bool) []any {
		out := make([]any, 0, len(list))
		for _, raw := range list {
			var head struct{ Name string }
			json.Unmarshal(raw, &head)
			if names != nil {
				names[head.Name] = true
			}
			out = append(out, raw)
		}
		return out
	}
	readTools = add(t.Read, nil)
	WriteTools = add(t.Write, writeNames)
	OwnerTools = add(t.Owner, OwnerNames)
	for k := range OwnerNames {
		writeNames[k] = true
	}
}

// IsWriteTool reports whether name is one of the write or owner tools.
func IsWriteTool(name string) bool { return writeNames[name] }
