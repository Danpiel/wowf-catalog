// Package mcp is the catalog's MCP server: JSON-RPC 2.0 over Streamable HTTP, stateless. POST /mcp takes one message
// (or a batch, as older clients send) and answers with JSON; notifications get 202 and no body.
//
// Reading needs nothing. The tools that upload and change addons need the author signed in: at /mcp/author the
// client signs in with OAuth (internal/portal/oauth.go: Battle.net in the browser, then refresh tokens), or it sends
// an API key from /account as the header "Authorization: Bearer <key>". The moderation tools are listed only for
// the site owner.
package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

// Protocols are the MCP versions the server speaks, newest first.
var Protocols = []string{"2025-11-25", "2025-06-18", "2025-03-26", "2024-11-05"}

const instructions = "Forever Addons: an open catalog of World of Warcraft: Forever addons and LibStub data libraries, with their " +
	"newest releases. Use list_addons to see them all, get_addon for one addon's details (download, install, " +
	"release notes, README and, for libraries, AGENTS.md), and search_catalog to find one by what it does. " +
	"Authors publish addons here. Signed in (connected to the server's /mcp/author address, which signs the author " +
	"in with Battle.net through OAuth and renews the access by itself; or with an API key from the site's /account " +
	"page sent as 'Authorization: Bearer <key>'), upload_addon (a one-time upload address for the zip) or " +
	"upload_addon_from_url (a zip in a GitHub release) add a new addon or a new version; whoami and my_addons show " +
	"the author's addons and their review status. An addon's first version waits for the site owner's review; later " +
	"versions go out at once."

// Error is a JSON-RPC error.
type Error struct {
	Code    int
	Message string
}

func (e *Error) Error() string { return e.Message }

// Writer is what the write tools need from the portal (accounts, uploads and moderation); nil when they are off.
type Writer interface {
	// Call runs a write tool for user (nil: no or a wrong key; keyGiven tells which) and returns its result.
	Call(snap *catalog.Snapshot, name string, args map[string]any, user any, keyGiven bool) (map[string]any, bool)
	// Tools are the write tools user may see.
	Tools(user any) []any
}

// Server answers MCP messages over a snapshot.
type Server struct {
	Snap     *catalog.Snapshot
	Writer   Writer
	User     any
	KeyGiven bool
	// Extra changes the answer to initialize (the author endpoint names itself).
	Name, Title, Instructions string
}

func textResult(text string, structured any) map[string]any {
	out := map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": false}
	if structured != nil {
		out["structuredContent"] = structured
	}
	return out
}

// ErrorResult is a tool's answer that failed.
func ErrorResult(text string) map[string]any {
	return map[string]any{"content": []any{map[string]any{"type": "text", "text": text}}, "isError": true}
}

// TextResult is a tool's answer: text, and structured content when there is some.
func TextResult(text string, structured any) map[string]any { return textResult(text, structured) }

func line(a *catalog.Addon) string {
	t := texts.Lang("en")
	head := fmt.Sprintf("**%s** (%s", a.Name, texts.Get(t.Map("kind"), a.Kind))
	if a.Version != "" {
		head += ", " + a.Version
	}
	head += ")"
	bits := []string{head}
	if s := site.Sentence(site.NotesOf(a, "en")); s != "" {
		bits = append(bits, s)
	}
	if len(a.Flavors) > 0 {
		fl := t.Map("flavors")
		names := make([]string, len(a.Flavors))
		for i, f := range a.Flavors {
			names[i] = texts.Get(fl, f)
		}
		bits = append(bits, "Games: "+strings.Join(names, ", ")+".")
	}
	dl := catalog.S(a.Download)
	if dl == "" {
		dl = catalog.S(a.GitHub)
	}
	if dl == "" {
		dl = catalog.S(a.ReleaseURL)
	}
	bits = append(bits, "Download: "+dl)
	return "- " + strings.Join(bits, " ")
}

func (s *Server) tools() []any {
	tools := append([]any{}, readTools...)
	if s.Writer != nil {
		tools = append(tools, s.Writer.Tools(s.User)...)
	}
	return tools
}

func str(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	}
	return fmt.Sprint(v)
}

// pyRepr is a value as Python's %r shows a string: 'x'.
func pyRepr(v any) string {
	s, ok := v.(string)
	if !ok {
		if v == nil {
			return "None"
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	if strings.Contains(s, "'") && !strings.Contains(s, `"`) {
		return `"` + s + `"`
	}
	return "'" + strings.ReplaceAll(strings.ReplaceAll(s, `\`, `\\`), "'", `\'`) + "'"
}

var wordRe = regexp.MustCompile(`[\p{L}\p{N}_]+`)

func (s *Server) callTool(name string, rawArgs any) (map[string]any, error) {
	args := map[string]any{}
	if rawArgs != nil {
		m, ok := rawArgs.(map[string]any)
		if !ok {
			return nil, &Error{-32602, "arguments must be an object"}
		}
		args = m
	}
	snap := s.Snap
	if writeNames[name] {
		if s.Writer == nil {
			return ErrorResult("Uploads are not open on this server yet."), nil
		}
		out, known := s.Writer.Call(snap, name, args, s.User, s.KeyGiven)
		if !known {
			return nil, &Error{-32602, "unknown tool " + pyRepr(name)}
		}
		return out, nil
	}
	switch name {
	case "list_addons":
		kind, game := str(args["kind"]), str(args["game"])
		var found []*catalog.Addon
		for _, a := range snap.Addons {
			if (kind == "" || a.Kind == kind) && (game == "" || contains(a.Flavors, game)) {
				found = append(found, a)
			}
		}
		return listResult(snap, found, "No addon matches."), nil
	case "get_addon":
		a := snap.Find(str(args["name"]))
		if a == nil {
			names := make([]string, len(snap.Addons))
			for i, x := range snap.Addons {
				names[i] = x.Name
			}
			return ErrorResult(fmt.Sprintf("No addon named %s. The catalog has: %s.", pyRepr(args["name"]), strings.Join(names, ", "))), nil
		}
		readme := true
		if b, ok := args["readme"].(bool); ok && !b {
			readme = false
		}
		return textResult(site.AddonMarkdown(snap, a, readme), nil), nil
	case "search_catalog":
		var words []string
		for _, w := range wordRe.FindAllString(strings.ToLower(str(args["query"])), -1) {
			if len([]rune(w)) > 1 {
				words = append(words, w)
			}
		}
		if len(words) == 0 {
			return nil, &Error{-32602, "query has no words"}
		}
		type scored struct {
			score int
			a     *catalog.Addon
		}
		var found []scored
		for _, a := range snap.Addons {
			head := []string{a.Name, a.Title}
			for _, k := range catalog.SortedKeys(a.Notes) {
				head = append(head, a.Notes[k])
			}
			h := strings.ToLower(strings.Join(head, " "))
			body := strings.ToLower(a.Readme) + " " + strings.ToLower(catalog.S(a.Agents))
			score, all := 0, true
			for _, w := range words {
				score += 5*strings.Count(h, w) + min(strings.Count(body, w), 20)
				if !strings.Contains(h, w) && !strings.Contains(body, w) {
					all = false
				}
			}
			if all {
				found = append(found, scored{score, a})
			}
		}
		sort.SliceStable(found, func(i, j int) bool { return found[i].score > found[j].score })
		addons := make([]*catalog.Addon, len(found))
		for i, f := range found {
			addons[i] = f.a
		}
		return listResult(snap, addons, fmt.Sprintf("Nothing in the catalog matches %s.", pyRepr(args["query"]))), nil
	}
	return nil, &Error{-32602, "unknown tool " + pyRepr(name)}
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func listResult(snap *catalog.Snapshot, found []*catalog.Addon, none string) map[string]any {
	lines := make([]string, len(found))
	summaries := make([]any, len(found))
	for i, a := range found {
		lines[i] = line(a)
		summaries[i] = site.AddonSummary(a, snap.Site.URL)
	}
	text := strings.Join(lines, "\n")
	if text == "" {
		text = none
	}
	return textResult(text, map[string]any{"addons": summaries})
}

func (s *Server) resources() []any {
	out := []any{pyjson.Obj{{K: "uri", V: "wowf://catalog"}, {K: "name", V: "catalog"}, {K: "title", V: "The whole catalog (llms.txt)"},
		{K: "mimeType", V: "text/markdown"}}}
	for _, a := range s.Snap.Addons {
		out = append(out, pyjson.Obj{{K: "uri", V: "wowf://addons/" + a.Name}, {K: "name", V: a.Name}, {K: "title", V: a.Name},
			{K: "description", V: site.NotesOf(a, "en")}, {K: "mimeType", V: "text/markdown"}})
	}
	out = append(out, pyjson.Obj{{K: "uri", V: "wowf://catalog.json"}, {K: "name", V: "catalog.json"},
		{K: "title", V: "The catalog as JSON"}, {K: "mimeType", V: "application/json"}})
	return out
}

var addonURI = regexp.MustCompile(`^wowf://addons/(.+)$`)

func (s *Server) readResource(uri string) (any, error) {
	switch uri {
	case "wowf://catalog":
		return map[string]any{"uri": uri, "mimeType": "text/markdown", "text": site.LLMSTxt(s.Snap)}, nil
	case "wowf://catalog.json":
		body, _ := catalog.MarshalIndent(site.CatalogJSON(s.Snap))
		return map[string]any{"uri": uri, "mimeType": "application/json", "text": string(body)}, nil
	}
	var a *catalog.Addon
	if m := addonURI.FindStringSubmatch(uri); m != nil {
		a = s.Snap.Find(m[1])
	}
	if a == nil {
		return nil, &Error{-32002, "resource not found: " + uri}
	}
	return map[string]any{"uri": uri, "mimeType": "text/markdown", "text": site.AddonMarkdown(s.Snap, a, true)}, nil
}

// message is one JSON-RPC message, its id kept as it came.
type message map[string]json.RawMessage

func rpcError(id json.RawMessage, code int, msg string) map[string]any {
	var idv any = nil
	if id != nil {
		idv = id
	}
	return map[string]any{"jsonrpc": "2.0", "id": idv, "error": map[string]any{"code": code, "message": msg}}
}

// handleOne is the answer to one JSON-RPC message, or nil for a notification.
func (s *Server) handleOne(raw json.RawMessage) map[string]any {
	var msg message
	if json.Unmarshal(raw, &msg) != nil || msg == nil {
		return rpcError(nil, -32600, "invalid request")
	}
	var version, method string
	jsonErr1 := json.Unmarshal(msg["jsonrpc"], &version)
	jsonErr2 := json.Unmarshal(msg["method"], &method)
	if jsonErr1 != nil || version != "2.0" || jsonErr2 != nil {
		if _, ok := msg["result"]; ok {
			return nil // (a client's answer to a request we never send)
		}
		if _, ok := msg["error"]; ok {
			return nil
		}
		return rpcError(msg["id"], -32600, "invalid request")
	}
	id, hasID := msg["id"]
	params := map[string]any{}
	if p, ok := msg["params"]; ok && !bytes.Equal(bytes.TrimSpace(p), []byte("null")) {
		var m map[string]any
		if json.Unmarshal(p, &m) == nil && m != nil {
			params = m
		}
	}
	var result any
	var err error
	switch {
	case method == "initialize":
		asked := str(params["protocolVersion"])
		proto := Protocols[0]
		for _, p := range Protocols {
			if p == asked {
				proto = asked
			}
		}
		name, title, instr := s.Name, s.Title, s.Instructions
		if name == "" {
			name, title, instr = "forever-addons-catalog", "Forever Addons", instructions
		}
		result = map[string]any{"protocolVersion": proto,
			"capabilities": map[string]any{"tools": map[string]any{"listChanged": false}, "resources": map[string]any{"listChanged": false}},
			"serverInfo": map[string]any{"name": name, "title": title, "version": catalog.Version,
				"websiteUrl": s.Snap.Site.URL},
			"instructions": instr}
	case method == "ping":
		result = map[string]any{}
	case method == "tools/list":
		result = map[string]any{"tools": s.tools()}
	case method == "tools/call":
		name, _ := params["name"].(string)
		result, err = s.callTool(name, params["arguments"])
	case method == "resources/list":
		result = map[string]any{"resources": s.resources()}
	case method == "resources/templates/list":
		result = map[string]any{"resourceTemplates": []any{map[string]any{"uriTemplate": "wowf://addons/{name}", "name": "addon",
			"title": "One addon as markdown", "mimeType": "text/markdown"}}}
	case method == "resources/read":
		var c any
		c, err = s.readResource(str(params["uri"]))
		if err == nil {
			result = map[string]any{"contents": []any{c}}
		}
	case method == "prompts/list":
		result = map[string]any{"prompts": []any{}}
	case strings.HasPrefix(method, "notifications/"):
		return nil
	default:
		err = &Error{-32601, "method not found: " + method}
	}
	if !hasID {
		return nil
	}
	if err != nil {
		e, ok := err.(*Error)
		if !ok {
			e = &Error{-32603, err.Error()}
		}
		return rpcError(id, e.Code, e.Message)
	}
	return map[string]any{"jsonrpc": "2.0", "id": id, "result": result}
}

// Handle is (status, answer) for a POST's body: answer is a map, a list or nil (202, no body).
func (s *Server) Handle(body []byte) (int, any) {
	trimmed := bytes.TrimSpace(body)
	if !json.Valid(trimmed) {
		return 400, rpcError(nil, -32700, "parse error")
	}
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var list []json.RawMessage
		if json.Unmarshal(trimmed, &list) != nil {
			return 400, rpcError(nil, -32700, "parse error")
		}
		if len(list) == 0 {
			return 400, rpcError(nil, -32600, "empty batch")
		}
		var answers []any
		for _, m := range list {
			if a := s.handleOne(m); a != nil {
				answers = append(answers, a)
			}
		}
		if len(answers) == 0 {
			return 202, nil
		}
		return 200, answers
	}
	if a := s.handleOne(trimmed); a != nil {
		return 200, a
	}
	return 202, nil
}
