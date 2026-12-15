package site

import (
	"strconv"
	"strings"

	"github.com/Danpiel/wowf-catalog/internal/texts"
)

// TagLang is the site language for one language tag of Accept-Language (ru, de-AT, pt-PT, zh-Hant-TW, ...); ""
// for a language the site does not have.
func TagLang(tag string) string {
	parts := strings.Split(strings.ToLower(strings.TrimSpace(tag)), "-")
	switch primary := parts[0]; primary {
	case "en", "ru", "de", "fr", "es", "it", "ko":
		return primary
	case "pt":
		return "pt-br"
	case "zh":
		has := func(s string) bool {
			for _, p := range parts {
				if p == s {
					return true
				}
			}
			return false
		}
		region := len(parts) > 1 && (parts[1] == "tw" || parts[1] == "hk" || parts[1] == "mo")
		if has("hant") || (region && !has("hans")) {
			return "zh-tw"
		}
		return "zh-cn"
	}
	return ""
}

// AcceptLang is the best supported language of an Accept-Language header (q-values and order respected; for equal
// q the earlier tag wins), "en" when it names none that the site has or is empty.
func AcceptLang(header string) string {
	if len(header) > 1000 {
		header = header[:1000]
	}
	best, bestQ := "", 0.0
	for _, item := range strings.Split(header, ",") {
		tag, params, _ := strings.Cut(item, ";")
		q := 1.0
		for _, param := range strings.Split(params, ";") {
			name, value, _ := strings.Cut(param, "=")
			if strings.ToLower(strings.TrimSpace(name)) == "q" {
				v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
				if err != nil {
					v = 0
				}
				q = v
			}
		}
		if strings.TrimSpace(tag) == "" || q <= 0 {
			continue
		}
		if lang := TagLang(tag); lang != "" && q > bestQ {
			best, bestQ = lang, q
		}
	}
	if best == "" {
		return "en"
	}
	return best
}

// Cookie is a cookie's value in a Cookie header, the first of that name; "" for none.
func Cookie(header, name string) string {
	if len(header) > 8000 {
		header = header[:8000]
	}
	for _, item := range strings.Split(header, ";") {
		key, value, _ := strings.Cut(strings.TrimSpace(item), "=")
		if key == name {
			return value
		}
	}
	return ""
}

// CookieLang is the language in the lang cookie, "" for none or for a value the site does not have.
func CookieLang(header string) string {
	if len(header) > 4000 {
		header = header[:4000]
	}
	for _, item := range strings.Split(header, ";") {
		name, value, _ := strings.Cut(strings.TrimSpace(item), "=")
		if name == "lang" && texts.Known(value) {
			return value
		}
	}
	return ""
}

// WantedLang is the language a visitor of an English (unprefixed) page wants: the lang cookie, else
// Accept-Language.
func WantedLang(cookieHeader, acceptLanguage string) string {
	if l := CookieLang(cookieHeader); l != "" {
		return l
	}
	return AcceptLang(acceptLanguage)
}
