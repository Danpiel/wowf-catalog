package portal

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/mcp"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/uploads"
)

func eq(parts []string, want ...string) bool {
	if len(parts) != len(want) {
		return false
	}
	for i := range parts {
		if parts[i] != want[i] {
			return false
		}
	}
	return true
}

// apiParts are the parts of an /api/v1/ path, each decoded.
func apiParts(r *http.Request) []string {
	path := r.URL.EscapedPath()
	if path == "/api/v1" {
		return []string{""}
	}
	parts := strings.Split(strings.Trim(strings.TrimPrefix(path, "/api/v1/"), "/"), "/")
	for i, part := range parts {
		if s, err := url.PathUnescape(part); err == nil {
			parts[i] = s
		}
	}
	return parts
}

func (p *Portal) api(w http.ResponseWriter, r *http.Request) error {
	parts := apiParts(r)
	m := r.Method
	get := m == "GET" || m == "HEAD"

	// A one-time upload address (from upload_addon / POST /api/v1/slots): the address is the key.
	if len(parts) == 2 && parts[0] == "upload" && (m == "PUT" || m == "POST") {
		slot, err := p.DB.TakeSlot(parts[1])
		if err != nil {
			return err
		}
		if slot == nil {
			return fail(404, "this upload address is unknown, used or expired: ask for a new one")
		}
		src, err := p.receive(r)
		if err != nil {
			return err
		}
		out, err := p.Upload(slot.User, src, slot.Name, "", slot.Changelog)
		if err != nil {
			return err
		}
		jsonAnswer(w, r, 201, out)
		return nil
	}

	if eq(parts, "") || eq(parts, "openapi") {
		jsonAnswer(w, r, 200, APIHelp(p.Cfg.PublicURL))
		return nil
	}
	user, err := p.apiUser(r, !get)
	if err != nil {
		return err
	}
	q := query(r)
	answer := func(status int, out any, err error) error {
		if err != nil {
			return err
		}
		jsonAnswer(w, r, status, out)
		return nil
	}

	switch {
	case eq(parts, "me") && get:
		out, err := p.Me(user)
		return answer(200, out, err)
	case eq(parts, "upload") && (m == "POST" || m == "PUT"):
		src, err := p.receive(r)
		if err != nil {
			return err
		}
		out, err := p.Upload(user, src, q["name"], q["version"], q["changelog"])
		return answer(201, out, err)
	case eq(parts, "upload-url") && m == "POST":
		data, err := p.jsonBody(r)
		if err != nil {
			return err
		}
		out, err := p.UploadFromURL(user, str(data["url"]), str(data["name"]), str(data["changelog"]))
		return answer(201, out, err)
	case eq(parts, "slots") && m == "POST":
		data, err := p.jsonBody(r)
		if err != nil {
			return err
		}
		out, err := p.NewSlot(user, str(data["name"]), str(data["changelog"]))
		return answer(201, out, err)
	case eq(parts, "addons") && get:
		list, err := p.AddonInfos(user.ID, 20)
		return answer(200, obj("addons", list), err)
	case len(parts) == 2 && parts[0] == "addons" && get:
		a, err := p.DB.Addon(parts[1])
		if err != nil {
			return err
		}
		if a == nil || (a.OwnerID != user.ID && !user.Owner()) {
			return fail(404, "no addon of yours named %s", parts[1])
		}
		out, err := p.AddonInfo(a, 100)
		return answer(200, out, err)
	case len(parts) == 2 && parts[0] == "addons" && m == "PATCH":
		data, err := p.jsonBody(r)
		if err != nil {
			return err
		}
		if err := p.EditAddon(user, parts[1], data); err != nil {
			return err
		}
		a, err := p.DB.Addon(parts[1])
		if err != nil || a == nil {
			return fail(404, "no addon named %s", parts[1])
		}
		out, err := p.AddonInfo(a, 20)
		return answer(200, out, err)
	case len(parts) == 3 && parts[0] == "addons" && parts[2] == "logo" && (m == "PUT" || m == "POST"):
		png, err := readBody(r, uploads.MaxLogo)
		if err != nil {
			return err
		}
		if err := p.SetLogo(user, parts[1], png); err != nil {
			return err
		}
		return answer(200, obj("ok", true), nil)
	case eq(parts, "tokens") && get:
		tokens, err := p.DB.APITokens(user.ID)
		return answer(200, obj("tokens", tokens), err)
	case eq(parts, "tokens") && m == "POST":
		data, err := p.jsonBody(r)
		if err != nil {
			return err
		}
		token, tid, err := p.DB.NewAPIToken(user.ID, or(str(data["name"]), "API key"))
		if db.IsKind(err, db.Limit) {
			return fail(400, "you have %d keys already; revoke one first", db.MaxTokens)
		} else if err != nil {
			return err
		}
		return answer(201, obj("id", tid, "token", token, "note", "shown once: keep it secret, like a password"), nil)
	case len(parts) == 2 && parts[0] == "tokens" && m == "DELETE" && isDigits(parts[1]):
		tid, _ := strconv.ParseInt(parts[1], 10, 64)
		ok, err := p.DB.RevokeToken(user.ID, tid)
		if err != nil {
			return err
		}
		if !ok {
			return fail(404, "no such key")
		}
		return answer(200, obj("ok", true), nil)
	}

	if parts[0] == "admin" {
		if err := needOwner(user); err != nil {
			return err
		}
		switch {
		case eq(parts, "admin", "queue") && get:
			queue, err := p.Queue()
			return answer(200, obj("queue", queue), err)
		case len(parts) == 4 && parts[1] == "addons" && m == "POST":
			data, err := p.jsonBody(r)
			if err != nil {
				return err
			}
			out, err := p.Moderate(user, parts[2], parts[3], str(data["note"]))
			return answer(200, out, err)
		case len(parts) == 6 && parts[1] == "addons" && parts[3] == "versions" && m == "POST" &&
			(parts[5] == "hide" || parts[5] == "restore"):
			out, err := p.VersionVisibility(user, parts[2], parts[4], parts[5] == "hide")
			return answer(200, out, err)
		case len(parts) == 4 && parts[1] == "users" && m == "POST" && (parts[3] == "block" || parts[3] == "unblock"):
			out, err := p.Block(user, parts[2], parts[3] == "block")
			return answer(200, out, err)
		case eq(parts, "admin", "reviews") && m == "POST":
			d, err := p.jsonBody(r)
			if err != nil {
				return err
			}
			out, err := p.Review(user, str(d["name"]), str(d["version"]), str(d["verdict"]), str(d["note"]), str(d["reviewer"]))
			return answer(201, out, err)
		}
	}
	return fail(404, "no such API call; GET %s/api/v1 lists them", p.Cfg.PublicURL)
}

func (p *Portal) jsonBody(r *http.Request) (map[string]any, error) {
	body, err := readBody(r, MaxForm)
	if err != nil {
		return nil, err
	}
	return jsonArgs(body)
}

// ------------------------------------------------------------------ the zips

func (p *Portal) serveFile(w http.ResponseWriter, r *http.Request, path string) error {
	parts := strings.Split(strings.TrimPrefix(path, "/files/"), "/")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return fail(404, "Not found")
	}
	row, err := p.DB.VersionByFile(parts[0], parts[1])
	if err != nil {
		return err
	}
	if row == nil {
		return fail(404, "Not found")
	}
	public := row.Status == "published" && row.AddonStatus == "approved" && !row.Blocked
	if !public {
		viewer, _ := p.viewer(r)
		if viewer == nil || (!viewer.Owner() && viewer.ID != row.OwnerID) {
			return fail(404, "Not found")
		}
	}
	if strings.ContainsAny(row.Addon+row.File, `/\`) {
		return fail(404, "Not found")
	}
	f, err := os.Open(filepath.Join(p.files, row.Addon, row.File))
	if err != nil {
		return fail(404, "Not found")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return fail(404, "Not found")
	}
	etag := `"` + row.SHA256[:min(32, len(row.SHA256))] + `"`
	h := w.Header()
	h.Set("Server", "wowf-catalog/"+catalog.Version)
	if r.Header.Get("If-None-Match") == etag {
		h.Set("ETag", etag)
		h.Set("Content-Length", "0")
		w.WriteHeader(304)
		return nil
	}
	cache := "private, no-store"
	if public {
		cache = "public, max-age=31536000, immutable"
	}
	h.Set("Content-Type", "application/zip")
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	h.Set("ETag", etag)
	h.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, strings.ReplaceAll(row.File, `"`, "")))
	h.Set("Cache-Control", cache)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Access-Control-Allow-Origin", "*")
	w.WriteHeader(200)
	if r.Method != "HEAD" {
		io.Copy(w, f)
	}
	return nil
}

// ------------------------------------------------------------------ MCP's write tools

const keyNeeded = "This tool needs the author signed in. Connect to {url}/mcp/author instead of {url}/mcp: the " +
	"assistant opens the site in the browser to sign in with Battle.net (OAuth) and renews its access by itself " +
	"(Claude Code: claude mcp add --transport http forever-addons-catalog {url}/mcp/author, then /mcp and " +
	"Authenticate). Scripts can send an API key from {url}/account as the header 'Authorization: Bearer <key>'."

// Tools are the write tools user may see.
func (p *Portal) Tools(user any) []any {
	tools := append([]any{}, mcp.WriteTools...)
	if u, ok := user.(*db.User); ok && u.Owner() {
		tools = append(tools, mcp.OwnerTools...)
	}
	return tools
}

// Call runs a write tool for user (nil: no or a wrong key; keyGiven tells which). false for a tool it doesn't know.
func (p *Portal) Call(snap *catalog.Snapshot, name string, args map[string]any, userAny any, keyGiven bool) (map[string]any, bool) {
	base := strings.TrimRight(snap.Site.URL, "/")
	user, _ := userAny.(*db.User)
	if user == nil {
		prefix := ""
		if keyGiven {
			prefix = "The API key is wrong or was revoked. "
		}
		return mcp.ErrorResult(prefix + strings.ReplaceAll(keyNeeded, "{url}", base)), true
	}
	var out any
	var err error
	switch name {
	case "whoami":
		out, err = p.Me(user)
	case "my_addons":
		var list []any
		list, err = p.AddonInfos(user.ID, 20)
		out = obj("addons", list)
	case "upload_addon":
		var slot pyjson.Obj
		slot, err = p.NewSlot(user, str(args["name"]), str(args["changelog"]))
		if err == nil {
			return mcp.TextResult(fmt.Sprintf("Upload the zip with one PUT to this address within an hour (it works "+
				"once):\n\n%s\n\n%s", slot.Get("upload_url"), slot.Get("curl")), slot), true
		}
	case "upload_addon_from_url":
		var res pyjson.Obj
		res, err = p.UploadFromURL(user, str(args["url"]), str(args["name"]), str(args["changelog"]))
		if err == nil {
			return mcp.TextResult(str(res.Get("message")), res), true
		}
	case "update_addon_info":
		fields := map[string]any{}
		for _, k := range []string{"title", "description", "homepage", "license", "kind"} {
			if v, ok := args[k]; ok {
				fields[k] = v
			}
		}
		addon := str(args["name"])
		if err = p.EditAddon(user, addon, fields); err == nil {
			var a *db.Addon
			if a, err = p.DB.Addon(addon); err == nil && a != nil {
				out, err = p.AddonInfo(a, 20)
			}
		}
	default:
		if !mcp.OwnerNames[name] {
			return nil, false
		}
		if !user.Owner() {
			return mcp.ErrorResult(fmt.Sprintf("Only the site owner can use %s.", name)), true
		}
		switch name {
		case "review_queue":
			var queue []pyjson.Obj
			queue, err = p.Queue()
			out = obj("queue", queue)
		case "moderate_addon":
			out, err = p.Moderate(user, str(args["name"]), str(args["action"]), str(args["note"]))
		case "set_version_hidden":
			out, err = p.VersionVisibility(user, str(args["name"]), str(args["version"]), truthy(args["hidden"]))
		case "block_author":
			out, err = p.Block(user, str(args["user"]), truthy(args["blocked"]))
		case "add_review":
			out, err = p.Review(user, str(args["name"]), str(args["version"]), str(args["verdict"]), str(args["note"]),
				str(args["reviewer"]))
		default:
			return nil, false
		}
	}
	if err != nil {
		return mcp.ErrorResult(asHTTPError(err).Msg), true
	}
	return mcp.TextResult(pyjson.DumpsIndent(out, 1), out), true
}

// APIHelp is what GET /api/v1 answers: the calls.
func APIHelp(base string) pyjson.Obj {
	return obj(
		"about", fmt.Sprintf("The Forever Addons catalog's API. Authenticate with an API key from %s/account as the "+
			"header 'Authorization: Bearer <key>'. Uploads take the addon's zip as the request body.", base),
		"calls", obj(
			"GET /api/v1/me", "your account and addons",
			"POST /api/v1/upload?name=&version=&changelog=", "upload a zip (body: the zip). name: the addon's folder "+
				"when the zip has several; version: when the toc has none",
			"POST /api/v1/upload-url", "{url, name?, changelog?}: upload a .zip from a GitHub release",
			"POST /api/v1/slots", "{name?, changelog?}: a one-time upload address that needs no key "+
				"(PUT the zip there within an hour)",
			"GET /api/v1/addons", "your addons with their versions and review status",
			"PATCH /api/v1/addons/<name>", "{title?, description?, homepage?, license?, kind?}",
			"PUT /api/v1/addons/<name>/logo", "body: a PNG up to 1 MB",
			"GET|POST /api/v1/tokens, DELETE /api/v1/tokens/<id>", "your API keys",
			"GET /api/v1/admin/queue", "(site owner) addons waiting for review",
			"POST /api/v1/admin/addons/<name>/<approve|reject|hide|restore|delete>", "(site owner) {note?}; "+
				"delete frees the name",
			"POST /api/v1/admin/addons/<name>/versions/<version>/<hide|restore>", "(site owner)",
			"POST /api/v1/admin/users/<id or BattleTag>/<block|unblock>", "(site owner)",
			"POST /api/v1/admin/reviews", "(site owner) {name, version?, verdict: ok|concern|reject|note, note, "+
				"reviewer?}: a review note, e.g. from an AI reviewer",
		),
		"mcp", fmt.Sprintf("%s/mcp/author signs an MCP client in with OAuth (Battle.net in the browser; the client "+
			"renews its access by itself); %s/mcp reads without signing in, and the same key as an Authorization "+
			"header enables the upload tools there", base, base),
	)
}
