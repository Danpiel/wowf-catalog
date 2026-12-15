package portal

import (
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/pyjson"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
	"github.com/Danpiel/wowf-catalog/internal/uploads"
)

// ------------------------------------------------------------------ forms of the pages

func (p *Portal) form(w http.ResponseWriter, r *http.Request, path string) error {
	limit := int64(MaxForm)
	if path == "/upload" || path == "/account/addon" {
		limit = MaxMultipart
	}
	fields, files, err := parseForm(r, limit)
	if err != nil {
		return err
	}
	lang := formLang(fields["lang"])
	user, csrf := p.viewer(r)
	if user == nil {
		redirect(w, r, 303, texts.Prefix(lang)+"/account")
		return nil
	}
	if p.checkCSRF(r, csrf, fields["csrf"]) != nil {
		return p.page(w, r, "/account", lang, user, csrf, pageExtra{flash: &flash{"bad", texts.PT(lang, "error_csrf")}, status: 403})
	}
	back := texts.Prefix(lang) + "/account"
	if strings.HasPrefix(path, "/admin") {
		back = texts.Prefix(lang) + "/admin"
	}
	switch path {
	case "/upload":
		zip := files["zip"]
		if len(zip.data) == 0 {
			return p.page(w, r, "/upload", lang, user, csrf, pageExtra{status: 400,
				flash: &flash{"bad", texts.PT(lang, "result_failed", "error", "choose the addon's zip")}})
		}
		src, err := uploads.TempPath(p.incoming, ".zip")
		if err != nil {
			return err
		}
		if err := os.WriteFile(src, zip.data, 0o644); err != nil {
			os.Remove(src)
			return err
		}
		result, err := p.Upload(user, src, fields["name"], "", fields["changelog"])
		if err != nil {
			he := asHTTPError(err)
			return p.page(w, r, "/upload", lang, user, csrf, pageExtra{status: he.Status,
				flash: &flash{"bad", texts.PT(lang, "result_failed", "error", he.Msg)}})
		}
		return p.page(w, r, "/upload", lang, user, csrf, pageExtra{result: result})
	case "/account/token":
		token, _, err := p.DB.NewAPIToken(user.ID, or(strings.TrimSpace(fields["name"]), "API key"))
		if db.IsKind(err, db.Limit) {
			return p.page(w, r, "/account", lang, user, csrf, pageExtra{status: 400,
				flash: &flash{"bad", fmt.Sprintf("%d keys at most: revoke one first.", db.MaxTokens)}})
		} else if err != nil {
			return err
		}
		return p.page(w, r, "/account", lang, user, csrf, pageExtra{newToken: token})
	case "/account/token/revoke":
		if isDigits(fields["id"]) {
			tid, _ := strconv.ParseInt(fields["id"], 10, 64)
			if _, err := p.DB.RevokeToken(user.ID, tid); err != nil {
				return err
			}
		}
		redirect(w, r, 303, back+"#keys")
		return nil
	case "/account/grant/revoke":
		if isDigits(fields["id"]) {
			gid, _ := strconv.ParseInt(fields["id"], 10, 64)
			if _, err := p.DB.RevokeGrant(user.ID, gid); err != nil {
				return err
			}
		}
		redirect(w, r, 303, back+"#ai")
		return nil
	case "/account/addon":
		name := fields["name"]
		edit := map[string]any{}
		for _, k := range []string{"title", "homepage", "license", "description"} {
			if v, ok := fields[k]; ok {
				edit[k] = v
			}
		}
		err := p.EditAddon(user, name, edit)
		if logo := files["logo"]; err == nil && len(logo.data) > 0 {
			err = p.SetLogo(user, name, logo.data)
		}
		if err != nil {
			he := asHTTPError(err)
			return p.page(w, r, "/account", lang, user, csrf, pageExtra{flash: &flash{"bad", he.Msg}, status: he.Status})
		}
		return p.page(w, r, "/account", lang, user, csrf, pageExtra{flash: &flash{"good", texts.PT(lang, "saved")}})
	case "/admin/action":
		if err := needOwner(user); err != nil {
			return err
		}
		action, name := fields["action"], fields["name"]
		var err error
		switch action {
		case "approve", "reject", "hide", "restore", "delete":
			_, err = p.Moderate(user, name, action, fields["note"])
		case "hide_version", "restore_version":
			_, err = p.VersionVisibility(user, name, fields["version"], action == "hide_version")
		case "block", "unblock":
			_, err = p.Block(user, fields["user"], action == "block")
		default:
			err = fail(400, "unknown action")
		}
		if err != nil {
			return err
		}
		redirect(w, r, 303, back+"?done=1")
		return nil
	}
	return fail(404, "Not found")
}

// ------------------------------------------------------------------ the pages

type flash struct{ kind, text string }

type pageExtra struct {
	flash    *flash
	result   pyjson.Obj
	newToken string
	status   int
}

func (p *Portal) page(w http.ResponseWriter, r *http.Request, path, lang string, user *db.User, csrf string, x pageExtra) error {
	status := x.status
	if status == 0 {
		status = 200
	}
	if path == "/admin" {
		if !user.Owner() {
			return fail(404, "Not found")
		}
		body, err := p.adminBody(lang, csrf)
		if err != nil {
			return err
		}
		p.render(w, r, lang, path, texts.AT(lang, "admin_title"), body, status, nil)
		return nil
	}
	if user == nil {
		title := texts.PT(lang, "signin_title")
		lead, heading := texts.PT(lang, "signin_lead"), title
		if path == "/upload" {
			lead, heading = texts.PT(lang, "upload_signin"), texts.PT(lang, "upload_title")
		}
		button := fmt.Sprintf(`<p class="flash">%s</p>`, esc(texts.PT(lang, "closed")))
		if p.loginOpen() {
			button = fmt.Sprintf(`<p><a class="btn primary bnet" href="/auth/battlenet/login?next=%s">%s</a></p>`,
				quote(texts.Prefix(lang)+path), esc(texts.PT(lang, "signin_button")))
		}
		body := fmt.Sprintf(`<section class="portal narrow"><h1>%s</h1><p class="lead">%s</p>%s`+
			`<p class="small muted">%s</p></section>`, esc(heading), esc(lead), button, esc(texts.PT(lang, "signin_privacy")))
		p.render(w, r, lang, path, title, body, status, nil)
		return nil
	}
	if path == "/upload" {
		p.render(w, r, lang, path, texts.PT(lang, "upload_title"), p.uploadBody(lang, csrf, x.flash, x.result), status, nil)
		return nil
	}
	body, err := p.accountBody(lang, user, csrf, x.flash, x.newToken)
	if err != nil {
		return err
	}
	p.render(w, r, lang, path, texts.PT(lang, "account_title"), body, status, nil)
	return nil
}

func hidden(lang, csrf string) string {
	return fmt.Sprintf(`<input type="hidden" name="csrf" value="%s"><input type="hidden" name="lang" value="%s">`,
		esc(csrf), esc(lang))
}

func (p *Portal) accountBody(lang string, user *db.User, csrf string, fl *flash, newToken string) (string, error) {
	pre := texts.Prefix(lang)
	var b strings.Builder
	fmt.Fprintf(&b, `<section class="portal"><div class="head-row"><h1>%s</h1>`, esc(texts.PT(lang, "account_title")))
	fmt.Fprintf(&b, `<form method="post" action="/auth/logout">%s<button class="btn ghost" type="submit">%s</button>`+
		`</form></div>`, hidden(lang, csrf), esc(texts.PT(lang, "signout")))
	badge := ""
	if user.Owner() {
		badge = fmt.Sprintf(` <span class="badge">%s</span>`, esc(texts.PT(lang, "owner_badge")))
	}
	fmt.Fprintf(&b, `<p class="who">%s%s <span class="muted small">· %s</span></p>`,
		esc(texts.PT(lang, "signed_in_as", "tag", user.BattleTag)), badge, esc(texts.PT(lang, "account_id", "id", user.BnetID)))
	if fl != nil {
		fmt.Fprintf(&b, `<p class="flash %s">%s</p>`, fl.kind, esc(fl.text))
	}
	if user.Owner() {
		queue, err := p.DB.Queue()
		if err != nil {
			return "", err
		}
		n := len(queue)
		cls := ""
		if n > 0 {
			cls = " primary"
		}
		fmt.Fprintf(&b, `<p><a class="btn%s" href="%s/admin">%s</a></p>`, cls, pre, esc(texts.PT(lang, "admin_link", "n", n)))
	}

	fmt.Fprintf(&b, `<div class="head-row section-head"><h2>%s</h2><a class="btn primary" href="%s/upload">%s</a></div>`,
		esc(texts.PT(lang, "your_addons")), pre, esc(texts.PT(lang, "add_addon")))
	mine, err := p.DB.AddonsOf(user.ID)
	if err != nil {
		return "", err
	}
	if len(mine) == 0 {
		fmt.Fprintf(&b, `<p class="muted">%s</p>`, esc(texts.PT(lang, "no_addons")))
	}
	b.WriteString(`<ul class="mine">`)
	for _, a := range mine {
		vs, err := p.DB.Versions(a.Name)
		if err != nil {
			return "", err
		}
		entry := p.catalogEntry(a.Name)
		live := entry != nil
		for _, v := range vs {
			if v.Status == "published" && a.Status == "approved" {
				live = true
			}
		}
		name := esc(a.Name)
		if live {
			name = fmt.Sprintf(`<a href="%s/addons/%s">%s</a>`, pre, quote(a.Name), esc(a.Name))
		}
		newest := ""
		if entry != nil {
			newest = entry.Version
		}
		if newest == "" && len(vs) > 0 {
			newest = vs[0].Version
		}
		if newest != "" {
			newest = fmt.Sprintf(` <span class="muted small">%s</span>`, esc(texts.PT(lang, "newest", "version", newest)))
		}
		fmt.Fprintf(&b, `<li><div class="row"><strong>%s</strong> <span class="status s-%s">%s</span>%s</div>`,
			name, esc(a.Status), esc(texts.PT(lang, "status_"+a.Status)), newest)
		if a.ReviewNote != "" {
			fmt.Fprintf(&b, `<p class="note">%s</p>`, esc(texts.PT(lang, "review_note", "note", a.ReviewNote)))
		}
		if p.githubTracked(a.Name) {
			link := ""
			if entry != nil && entry.Repo != nil && *entry.Repo != "" {
				href := "https://github.com/" + *entry.Repo
				if entry.GitHub != nil && *entry.GitHub != "" {
					href = *entry.GitHub
				}
				link = fmt.Sprintf(` <a href="%s">%s</a>`, esc(href), esc(*entry.Repo))
			}
			fmt.Fprintf(&b, `<p class="note">%s%s</p></li>`, esc(texts.PT(lang, "github_note")), link)
			continue
		}
		fmt.Fprintf(&b, `<details><summary>%s</summary><form method="post" action="/account/addon" `+
			`enctype="multipart/form-data" class="stack" data-island="addon-edit">%s<input type="hidden" name="name" value="%s">`+
			`<label>%s<input name="title" maxlength="100" value="%s"></label>`+
			`<label>%s<input name="homepage" type="url" maxlength="300" pattern="https://.+" value="%s"></label>`+
			`<label>%s<input name="license" maxlength="60" value="%s"></label>`+
			`<label>%s<textarea name="description" rows="8">%s</textarea></label>`+
			`<label>%s<input name="logo" type="file" accept="image/png"></label>`+
			`<p><button class="btn primary" type="submit">%s</button></p></form></details></li>`,
			esc(texts.PT(lang, "edit")), hidden(lang, csrf), esc(a.Name),
			esc(texts.PT(lang, "f_title")), esc(a.Title), esc(texts.PT(lang, "f_homepage")), esc(a.Homepage),
			esc(texts.PT(lang, "f_license")), esc(a.License), esc(texts.PT(lang, "f_description")),
			esc(a.Description), esc(texts.PT(lang, "f_logo")), esc(texts.PT(lang, "save")))
	}
	b.WriteString("</ul>")

	url := p.Cfg.PublicURL
	fmt.Fprintf(&b, `<h2 id="ai">%s</h2><p>%s</p><pre><code>claude mcp add --transport http forever-addons-catalog `+
		`%s/mcp/author</code></pre><p>%s</p>`, esc(texts.PT(lang, "ai_title")), esc(texts.PT(lang, "ai_lead")),
		esc(url), esc(texts.PT(lang, "ai_then")))
	fmt.Fprintf(&b, `<h3>%s</h3>`, esc(texts.PT(lang, "grants_title")))
	grants, err := p.DB.GrantsOf(user.ID)
	if err != nil {
		return "", err
	}
	if len(grants) > 0 {
		b.WriteString(`<table class="keys"><tbody>`)
		for _, g := range grants {
			used := texts.PT(lang, "token_never")
			if g.LastUsed != nil && *g.LastUsed != "" {
				used = texts.PT(lang, "token_used", "date", site.DateText(*g.LastUsed, lang))
			}
			fmt.Fprintf(&b, `<tr><td><strong>%s</strong></td><td class="muted small">%s · %s</td><td><form `+
				`method="post" action="/account/grant/revoke">%s<input type="hidden" name="id" value="%d">`+
				`<button class="btn ghost small" type="submit">%s</button></form></td></tr>`, esc(g.Name),
				esc(texts.PT(lang, "grant_since", "date", site.DateText(g.Created, lang))), esc(used),
				hidden(lang, csrf), g.ID, esc(texts.PT(lang, "grant_revoke")))
		}
		b.WriteString("</tbody></table>")
	} else {
		fmt.Fprintf(&b, `<p class="muted">%s</p>`, esc(texts.PT(lang, "grant_none")))
	}

	fmt.Fprintf(&b, `<h2 id="keys">%s</h2><p>%s</p>`, esc(texts.PT(lang, "tokens_title")), esc(texts.PT(lang, "tokens_lead")))
	b.WriteString(`<div id="keys-island" data-island="keys">`)
	if newToken != "" {
		fmt.Fprintf(&b, `<div class="flash good"><p>%s</p><pre class="token"><code>%s</code></pre></div>`,
			esc(texts.PT(lang, "token_new")), esc(newToken))
	}
	tokens, err := p.DB.APITokens(user.ID)
	if err != nil {
		return "", err
	}
	if len(tokens) > 0 {
		b.WriteString(`<table class="keys"><tbody>`)
		for _, t := range tokens {
			used := texts.PT(lang, "token_never")
			if t.LastUsed != nil {
				used = texts.PT(lang, "token_used", "date", site.DateText(*t.LastUsed, lang))
			}
			fmt.Fprintf(&b, `<tr><td><strong>%s</strong></td><td><code>%s</code></td><td class="muted small">%s · %s`+
				`</td><td><form method="post" action="/account/token/revoke">%s<input type="hidden" `+
				`name="id" value="%d"><button class="btn ghost small" type="submit">%s</button></form>`+
				`</td></tr>`, esc(t.Name), esc(t.Hint), esc(site.DateText(t.Created, lang)), esc(used),
				hidden(lang, csrf), t.ID, esc(texts.PT(lang, "token_revoke")))
		}
		b.WriteString("</tbody></table>")
	} else {
		fmt.Fprintf(&b, `<p class="muted">%s</p>`, esc(texts.PT(lang, "token_none")))
	}
	fmt.Fprintf(&b, `<form method="post" action="/account/token" class="inline">%s<label class="sr">%s</label>`+
		`<input name="name" maxlength="60" placeholder="%s"><button class="btn" type="submit">%s</button>`+
		`</form></div>`, hidden(lang, csrf), esc(texts.PT(lang, "token_name")), esc(texts.PT(lang, "token_name")),
		esc(texts.PT(lang, "token_create")))
	fmt.Fprintf(&b, `<pre><code>curl -H "Authorization: Bearer fa_…" --data-binary @MyAddon.zip \`+"\n"+
		`  "%s/api/v1/upload"</code></pre></section>`, esc(url))
	b.WriteString(p.islandData(lang, csrf, "account", "tokens", tokens))
	return b.String(), nil
}

func (p *Portal) uploadBody(lang, csrf string, fl *flash, result pyjson.Obj) string {
	pre := texts.Prefix(lang)
	var b strings.Builder
	fmt.Fprintf(&b, `<section class="portal narrow"><h1>%s</h1><p class="lead">%s</p>`,
		esc(texts.PT(lang, "upload_title")), esc(texts.PT(lang, "upload_lead")))
	b.WriteString(`<div id="upload-result">`)
	if fl != nil {
		fmt.Fprintf(&b, `<p class="flash %s">%s</p>`, fl.kind, esc(fl.text))
	}
	if result != nil {
		key, link := "result_pending", ""
		addon := str(result.Get("addon"))
		if result.Get("page") != nil {
			key = "result_published"
			link = fmt.Sprintf(`<p><a class="btn" href="%s/addons/%s">%s</a></p>`, pre, quote(addon), esc(texts.PT(lang, "open_page")))
		}
		fmt.Fprintf(&b, `<div class="flash good"><p>%s</p>%s</div>`,
			esc(texts.PT(lang, key, "name", addon, "version", str(result.Get("version")))), link)
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(&b, `<form method="post" action="/upload" enctype="multipart/form-data" class="stack upload" data-island="upload">%s`+
		`<label>%s<input name="zip" type="file" accept=".zip,application/zip" required></label>`+
		`<label>%s<input name="name" maxlength="64" pattern="[!A-Za-z0-9_][A-Za-z0-9_.!+\-]*"></label>`+
		`<label>%s<textarea name="changelog" rows="5"></textarea></label>`+
		`<p><button class="btn primary" type="submit">%s</button></p></form>`,
		hidden(lang, csrf), esc(texts.PT(lang, "f_zip")), esc(texts.PT(lang, "f_name")),
		esc(texts.PT(lang, "f_changelog")), esc(texts.PT(lang, "upload_button")))
	var rules strings.Builder
	for _, k := range []string{"rule_folder", "rule_version", "rule_size", "rule_review"} {
		fmt.Fprintf(&rules, "<li>%s</li>", esc(texts.PT(lang, k)))
	}
	fmt.Fprintf(&b, `<h2>%s</h2><ul class="rules">%s</ul>`, esc(texts.PT(lang, "rules_title")), rules.String())
	fmt.Fprintf(&b, `<h2>%s</h2><p>%s</p><pre><code>curl -H "Authorization: Bearer fa_…" \`+"\n"+
		`  --data-binary @MyAddon.zip "%s/api/v1/upload"</code></pre></section>`,
		esc(texts.PT(lang, "api_title")), esc(texts.PT(lang, "api_lead")), esc(p.Cfg.PublicURL))
	b.WriteString(p.islandData(lang, csrf, "upload"))
	return b.String()
}

func (p *Portal) adminBody(lang, csrf string) (string, error) {
	pre := texts.Prefix(lang)
	hid := hidden(lang, csrf)
	button := func(action, label, name, extra, cls string, note bool) string {
		noteField := ""
		if note {
			noteField = fmt.Sprintf(`<input name="note" maxlength="2000" placeholder="%s">`, esc(texts.AT(lang, "note")))
		}
		return fmt.Sprintf(`<form method="post" action="/admin/action" class="inline" data-island="admin">%s<input type="hidden" `+
			`name="action" value="%s"><input type="hidden" name="name" value="%s">%s%s<button class="%s" type="submit">%s`+
			`</button></form>`, hid, action, esc(name), extra, noteField, cls, esc(label))
	}
	const ghost = "btn ghost small"
	var b strings.Builder
	fmt.Fprintf(&b, `<section class="portal"><h1>%s</h1>`, esc(texts.AT(lang, "admin_title")))
	fmt.Fprintf(&b, `<h2>%s</h2>`, esc(texts.AT(lang, "queue_title")))
	queue, err := p.Queue()
	if err != nil {
		return "", err
	}
	if len(queue) == 0 {
		fmt.Fprintf(&b, `<p class="muted">%s</p>`, esc(texts.AT(lang, "queue_empty")))
	}
	for _, a := range queue {
		name := str(a.Get("name"))
		fmt.Fprintf(&b, `<article class="review"><h3>%s <span class="muted small">%s %s · %s %s</span></h3>`,
			esc(name), esc(texts.AT(lang, "author")), esc(str(a.Get("author"))), esc(texts.AT(lang, "uploaded")),
			esc(site.DateText(str(a.Get("uploaded")), lang)))
		for _, item := range a.Get("versions").([]any) {
			v := item.(pyjson.Obj)
			files := 0
			if n, err := strconv.Atoi(fmt.Sprint(v.Get("files"))); err == nil {
				files = n
			}
			sha := str(v.Get("sha256"))
			fmt.Fprintf(&b, `<p><strong>%s</strong> · %s · <a href="%s">%s</a> · <code>%s</code></p>`,
				esc(str(v.Get("version"))), esc(texts.AT(lang, "files", "n", files, "size", sizeText(v.Get("size").(int64)))),
				esc(str(v.Get("download"))), esc(texts.AT(lang, "download")), esc(sha[:min(16, len(sha))]))
			var lines []string
			if toc, ok := v.Get("toc").(pyjson.Obj); ok {
				for _, kv := range toc {
					lines = append(lines, fmt.Sprintf("%s: %s", kv.K, str(kv.V)))
				}
			}
			fmt.Fprintf(&b, `<details><summary>%s</summary><pre>%s</pre></details>`, esc(texts.AT(lang, "toc")),
				esc(strings.Join(lines, "\n")))
			if cl := str(v.Get("changelog")); cl != "" {
				fmt.Fprintf(&b, `<pre class="changelog">%s</pre>`, esc(cl))
			}
		}
		if d := str(a.Get("description")); d != "" {
			fmt.Fprintf(&b, `<details><summary>README</summary><pre>%s</pre></details>`, esc(d))
		}
		if reviews := a.Get("reviews").([]any); len(reviews) > 0 {
			var items strings.Builder
			for _, item := range reviews {
				r := item.(pyjson.Obj)
				fmt.Fprintf(&items, `<li><strong>%s</strong> %s: %s</li>`, esc(str(r.Get("reviewer"))),
					esc(str(r.Get("verdict"))), esc(str(r.Get("note"))))
			}
			fmt.Fprintf(&b, `<h4>%s</h4><ul>%s</ul>`, esc(texts.AT(lang, "reviews")), items.String())
		}
		fmt.Fprintf(&b, `<div class="actions">%s%s%s%s</div></article>`,
			button("approve", texts.AT(lang, "approve"), name, "", "btn primary small", false),
			button("reject", texts.AT(lang, "reject"), name, "", ghost, true),
			button("delete", texts.AT(lang, "delete"), name, "", ghost, false),
			button("block", texts.AT(lang, "block"), "", fmt.Sprintf(`<input type="hidden" name="user" value="%d">`,
				a.Get("author_id")), ghost, false))
	}

	fmt.Fprintf(&b, `<h2>%s</h2><table class="admin"><tbody>`, esc(texts.AT(lang, "all_title")))
	all, err := p.DB.AllAddons(300)
	if err != nil {
		return "", err
	}
	for _, a := range all {
		vs, err := p.DB.Versions(a.Name)
		if err != nil {
			return "", err
		}
		var versions []string
		for i, v := range vs {
			if i >= 5 {
				break
			}
			if v.Status != "published" && v.Status != "hidden" {
				continue
			}
			action := "hide_version"
			if v.Status == "hidden" {
				action = "restore_version"
			}
			versions = append(versions, esc(v.Version)+button(action, texts.AT(lang, action), a.Name,
				fmt.Sprintf(`<input type="hidden" name="version" value="%s">`, esc(v.Version)), ghost, false))
		}
		toggle := ""
		switch a.Status {
		case "hidden", "rejected":
			toggle = button("restore", texts.AT(lang, "restore"), a.Name, "", ghost, false)
		case "approved":
			toggle = button("hide", texts.AT(lang, "hide"), a.Name, "", ghost, false)
		}
		fmt.Fprintf(&b, `<tr><td><a href="%s/addons/%s">%s</a></td><td><span class="status s-%s">%s</span></td>`+
			`<td>%s</td><td class="small">%s</td><td>%s</td></tr>`, pre, quote(a.Name), esc(a.Name), esc(a.Status),
			esc(texts.PT(lang, "status_"+a.Status)), esc(a.OwnerTag), strings.Join(versions, " "), toggle)
	}
	b.WriteString(`</tbody></table>`)

	fmt.Fprintf(&b, `<h2>%s</h2><table class="admin"><tbody>`, esc(texts.AT(lang, "users_title")))
	users, err := p.DB.Users(200)
	if err != nil {
		return "", err
	}
	for _, u := range users {
		act := ""
		if u.Role != "owner" {
			action, label := "block", "block_user"
			if u.Blocked {
				action, label = "unblock", "unblock"
			}
			act = button(action, texts.AT(lang, label), "", fmt.Sprintf(`<input type="hidden" name="user" value="%d">`, u.ID), ghost, false)
		}
		role := u.Role
		if u.Blocked {
			role += " · blocked"
		}
		fmt.Fprintf(&b, `<tr><td>%s</td><td class="muted small">%s</td><td>%s</td><td>%d</td><td>%s</td></tr>`,
			esc(u.BattleTag), esc(u.BnetID), esc(role), u.Addons, act)
	}
	b.WriteString(`</tbody></table>`)

	fmt.Fprintf(&b, `<h2>%s</h2><table class="admin log"><tbody>`, esc(texts.AT(lang, "audit_title")))
	audit, err := p.DB.Audit(60)
	if err != nil {
		return "", err
	}
	for _, e := range audit {
		at := strings.ReplaceAll(e.At, "T", " ")
		tag := ""
		if e.BattleTag != nil {
			tag = *e.BattleTag
		}
		fmt.Fprintf(&b, `<tr><td class="small muted">%s</td><td>%s</td><td>%s</td><td>%s</td><td class="small">%s</td>`+
			`</tr>`, esc(at[:min(16, len(at))]), esc(tag), esc(e.Action), esc(e.Target), esc(db.Cut(e.Detail, 200)))
	}
	fmt.Fprintf(&b, `</tbody></table><p class="small muted">API: <code>%s/api/v1</code></p></section>`, esc(p.Cfg.PublicURL))
	b.WriteString(p.islandData(lang, csrf, "admin"))
	return b.String(), nil
}

// islandData is the data a portal page's islands need: the language, the CSRF token, the texts they show, how a
// date is written, and the page's own data (the account's keys).
func (p *Portal) islandData(lang, csrf, page string, extra ...any) string {
	keys := []string{"result_published", "result_pending", "result_failed", "open_page", "saved", "token_new",
		"token_never", "token_used", "token_revoke", "token_none", "token_name", "token_create", "uploading",
		"checking", "copy", "copied", "error_csrf"}
	t := pyjson.Obj{}
	for _, k := range keys {
		t = append(t, pyjson.KV{K: k, V: texts.PT(lang, k)})
	}
	tl := texts.Lang(lang)
	months := []any{}
	for _, m := range tl.List("months") {
		months = append(months, m)
	}
	data := obj("page", page, "lang", lang, "prefix", texts.Prefix(lang), "csrf", csrf, "texts", t,
		"date", tl.Str("date"), "months", months)
	data = append(data, obj(extra...)...)
	return site.DataIsland("portal-ui", data)
}
