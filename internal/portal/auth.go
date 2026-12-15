package portal

import (
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/internal/db"
	"github.com/Danpiel/wowf-catalog/internal/markup"
	"github.com/Danpiel/wowf-catalog/internal/site"
	"github.com/Danpiel/wowf-catalog/internal/texts"
)

var esc = markup.Esc

// formEncode is Python's urlencode of ordered pairs.
func formEncode(kv ...string) string {
	parts := make([]string, 0, len(kv)/2)
	for i := 0; i+1 < len(kv); i += 2 {
		parts = append(parts, url.QueryEscape(kv[i])+"="+url.QueryEscape(kv[i+1]))
	}
	return strings.Join(parts, "&")
}

func (p *Portal) auth(w http.ResponseWriter, r *http.Request, path string) error {
	q := query(r)
	get := r.Method == "GET" || r.Method == "HEAD"
	switch {
	case path == "/auth/battlenet/login" && get:
		next := safeNext(q["next"])
		if p.Cfg.ClientID == "" || p.Cfg.ClientSecret == "" {
			if p.Cfg.DevLogin {
				redirect(w, r, 302, "/auth/dev?next="+site.Quote(next, "/"))
				return nil
			}
			return fail(503, "Battle.net sign-in is not set up yet")
		}
		state, err := p.DB.NewState(next)
		if db.IsKind(err, db.Limit) {
			return fail(429, "too many sign-ins at once; try again in a few minutes")
		} else if err != nil {
			return err
		}
		target := p.Cfg.OAuth + "/authorize?" + formEncode("response_type", "code", "client_id", p.Cfg.ClientID,
			"redirect_uri", p.redirectURI(), "scope", "openid", "state", state)
		redirect(w, r, 302, target, p.cookieHeader(p.Cfg.OAuthCookie, state, 600))
		return nil
	case path == "/auth/battlenet/callback" && get:
		state, code := q["state"], q["code"]
		sent := cookie(r, p.Cfg.OAuthCookie)
		next, ok := "", false
		if state != "" && sent != "" && subtle.ConstantTimeCompare([]byte(state), []byte(sent)) == 1 {
			var err error
			if next, ok, err = p.DB.TakeState(state); err != nil {
				return err
			}
		}
		if !ok || code == "" || q["error"] != "" {
			p.loginFailed(w, r)
			return nil
		}
		bnetID, battletag, err := p.battlenetUser(code)
		if err != nil {
			log.Printf("wowf: Battle.net sign-in failed: %v", err)
			p.loginFailed(w, r)
			return nil
		}
		return p.signedIn(w, r, bnetID, battletag, next)
	case path == "/auth/dev" && get:
		host, _, _ := net.SplitHostPort(r.RemoteAddr)
		if !p.Cfg.DevLogin || (host != "127.0.0.1" && host != "::1") {
			return fail(404, "Not found")
		}
		tag := or(q["tag"], "Dev#1000")
		digits := strings.Map(func(r rune) rune {
			if r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, tag)
		return p.signedIn(w, r, "dev-"+or(q["id"], digits, "1000"), tag, safeNext(q["next"]))
	case path == "/auth/logout" && r.Method == "POST":
		fields, _, err := parseForm(r, MaxForm)
		if err != nil {
			return err
		}
		user, csrf := p.viewer(r)
		lang := formLang(fields["lang"])
		if user != nil {
			if err := p.checkCSRF(r, csrf, fields["csrf"]); err != nil {
				return err
			}
			if err := p.DB.EndSession(cookie(r, p.Cfg.SessionCookie)); err != nil {
				return err
			}
		}
		redirect(w, r, 303, texts.Prefix(lang)+"/", p.cookieHeader(p.Cfg.SessionCookie, "", 0))
		return nil
	}
	return fail(404, "Not found")
}

func (p *Portal) fetchJSON(req *http.Request) (map[string]any, error) {
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "forever-addons-catalog/"+catalog.Version)
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, req.URL.Redacted())
	}
	dec := json.NewDecoder(strings.NewReader(string(body)))
	dec.UseNumber()
	var out map[string]any
	if err := dec.Decode(&out); err != nil {
		return nil, err
	}
	return out, nil
}

// battlenetUser is the account number and BattleTag of an authorization code.
func (p *Portal) battlenetUser(code string) (string, string, error) {
	basic := base64.StdEncoding.EncodeToString([]byte(site.Quote(p.Cfg.ClientID, "") + ":" + site.Quote(p.Cfg.ClientSecret, "")))
	req, err := http.NewRequest("POST", p.Cfg.OAuth+"/token", strings.NewReader(formEncode("grant_type",
		"authorization_code", "code", code, "redirect_uri", p.redirectURI())))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tok, err := p.fetchJSON(req)
	if err != nil {
		return "", "", err
	}
	access, ok := tok["access_token"].(string)
	if !ok {
		return "", "", fmt.Errorf("no access_token in the answer")
	}
	req, err = http.NewRequest("GET", p.Cfg.OAuth+"/userinfo", nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Authorization", "Bearer "+access)
	info, err := p.fetchJSON(req)
	if err != nil {
		return "", "", err
	}
	bnetID := str(info["id"])
	if bnetID == "" {
		bnetID = str(info["sub"])
	}
	if bnetID == "" {
		return "", "", fmt.Errorf("no account id in the user info")
	}
	battletag := db.Cut(str(info["battletag"]), 40)
	if battletag == "" {
		last := bnetID
		if len(last) > 4 {
			last = last[len(last)-4:]
		}
		battletag = "Player#" + last
	}
	return bnetID, battletag, nil
}

func (p *Portal) wantedLang(r *http.Request) string {
	return site.WantedLang(r.Header.Get("Cookie"), r.Header.Get("Accept-Language"))
}

func (p *Portal) signedIn(w http.ResponseWriter, r *http.Request, bnetID, battletag, next string) error {
	user, err := p.DB.Login(bnetID, battletag, p.IsOwner(bnetID, battletag))
	if err != nil {
		return err
	}
	if user.Role == "owner" && !user.Blocked {
		if _, err := p.ClaimCatalog(user); err != nil {
			return err
		}
	}
	clear := p.cookieHeader(p.Cfg.OAuthCookie, "", 0)
	if user.Blocked {
		lang := p.wantedLang(r)
		body := fmt.Sprintf(`<section class="portal narrow"><h1>%s</h1><p class="flash bad">%s</p></section>`,
			esc(texts.PT(lang, "signin_title")), esc(texts.PT(lang, "blocked")))
		p.render(w, r, lang, "/account", texts.PT(lang, "signin_title"), body, 403, http.Header{"Set-Cookie": {clear}})
		return nil
	}
	token, err := p.DB.NewSession(user.ID, SessionDays)
	if err != nil {
		return err
	}
	redirect(w, r, 302, next, p.cookieHeader(p.Cfg.SessionCookie, token, SessionDays*86400), clear)
	return nil
}

func (p *Portal) loginFailed(w http.ResponseWriter, r *http.Request) {
	lang := p.wantedLang(r)
	body := fmt.Sprintf(`<section class="portal narrow"><h1>%s</h1><p class="flash bad">%s</p>`+
		`<p><a class="btn primary" href="/auth/battlenet/login?next=%s">%s</a></p></section>`,
		esc(texts.PT(lang, "signin_title")), esc(texts.PT(lang, "login_failed")),
		site.Quote(texts.Prefix(lang)+"/account", "/"), esc(texts.PT(lang, "signin_button")))
	p.render(w, r, lang, "/account", texts.PT(lang, "signin_title"), body, 400,
		http.Header{"Set-Cookie": {p.cookieHeader(p.Cfg.OAuthCookie, "", 0)}})
}
