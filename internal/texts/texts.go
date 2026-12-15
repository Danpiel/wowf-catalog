// Package texts holds the site's texts in every language of the WoW game client: T for the catalog pages and the
// program's page (/app, the keys app_*), AI for /ai (pages.json); P for the account, upload and sign-in pages and
// ADMIN (English and Russian) for the site owner's page (portal.json).
//
// Keep the HTML tags and the {placeholders} as they are. "date" is the date's form ({d} {m} {y}), "months" the month
// names in it, "decimal" the decimal separator. Change every language together; the tests fail when one lacks a key
// or a placeholder.
package texts

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// Langs are the languages of the WoW game client: the URL prefix (none for English), also the keys of T and AI.
var Langs = []string{"en", "ru", "de", "fr", "es", "it", "pt-br", "ko", "zh-cn", "zh-tw"}

// HTMLLang is each language's tag for <html lang> and hreflang.
var HTMLLang = map[string]string{"en": "en", "ru": "ru", "de": "de", "fr": "fr", "es": "es", "it": "it",
	"pt-br": "pt-BR", "ko": "ko", "zh-cn": "zh-CN", "zh-tw": "zh-TW"}

// Known reports whether lang is one of Langs.
func Known(lang string) bool {
	_, ok := HTMLLang[lang]
	return ok
}

// Prefix is a language's URL prefix: none for English.
func Prefix(lang string) string {
	if lang == "en" {
		return ""
	}
	return "/" + lang
}

//go:embed pages.json
var pagesJSON []byte

//go:embed portal.json
var portalJSON []byte

// Table is one language's texts: strings, and a few lists and maps.
type Table map[string]any

var (
	T, AI, P, ADMIN map[string]Table
)

func init() {
	var pages struct{ T, AI map[string]Table }
	var portal struct{ P, ADMIN map[string]Table }
	if err := json.Unmarshal(pagesJSON, &pages); err != nil {
		panic("texts: pages.json: " + err.Error())
	}
	if err := json.Unmarshal(portalJSON, &portal); err != nil {
		panic("texts: portal.json: " + err.Error())
	}
	T, AI, P, ADMIN = pages.T, pages.AI, portal.P, portal.ADMIN
}

// Str is a text of the table; "" for none.
func (t Table) Str(key string) string {
	s, _ := t[key].(string)
	return s
}

// List is a list of texts (months).
func (t Table) List(key string) []string {
	raw, _ := t[key].([]any)
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out
}

// Map is a map of texts (kind, flavors).
func (t Table) Map(key string) map[string]string {
	raw, _ := t[key].(map[string]any)
	out := make(map[string]string, len(raw))
	for k, v := range raw {
		s, _ := v.(string)
		out[k] = s
	}
	return out
}

// Get is m[k], or k for a key the map lacks (Python's m.get(k, k)).
func Get(m map[string]string, k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return k
}

// Pairs is a list of [a, b] pairs (AI's text: a path and what it is).
func (t Table) Pairs(key string) [][2]string {
	raw, _ := t[key].([]any)
	out := make([][2]string, 0, len(raw))
	for _, v := range raw {
		pair, _ := v.([]any)
		var p [2]string
		for i := 0; i < 2 && i < len(pair); i++ {
			p[i], _ = pair[i].(string)
		}
		out = append(out, p)
	}
	return out
}

// Format fills {name} placeholders as Python's str.format(name=...) does; kv are name, value pairs. Values are
// put in as they are (escape them first where the text is HTML).
func Format(text string, kv ...any) string {
	if len(kv) == 0 {
		return text
	}
	pairs := make([]string, 0, len(kv)+2)
	for i := 0; i+1 < len(kv); i += 2 {
		pairs = append(pairs, "{"+fmt.Sprint(kv[i])+"}", fmt.Sprint(kv[i+1]))
	}
	pairs = append(pairs, "{{", "{", "}}", "}")
	return strings.NewReplacer(pairs...).Replace(text)
}

// Lang is T of a language (English for an unknown one).
func Lang(lang string) Table {
	if t, ok := T[lang]; ok {
		return t
	}
	return T["en"]
}

// PT is a text of the account pages (P) in lang, English when lang lacks it, filled with kv.
func PT(lang, key string, kv ...any) string {
	text := P[lang].Str(key)
	if text == "" {
		text = P["en"].Str(key)
	}
	return Format(text, kv...)
}

// AT is a text of the site owner's page (ADMIN: English and Russian), filled with kv.
func AT(lang, key string, kv ...any) string {
	t, ok := ADMIN[lang]
	if !ok {
		t = ADMIN["en"]
	}
	text := t.Str(key)
	if text == "" {
		text = ADMIN["en"].Str(key)
	}
	return Format(text, kv...)
}
