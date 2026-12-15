package markup

import (
	"strings"

	"golang.org/x/net/html"
)

var allowed = map[string]bool{"p": true, "br": true, "ul": true, "ol": true, "li": true, "strong": true, "b": true,
	"em": true, "i": true, "code": true, "pre": true, "a": true, "h1": true, "h2": true, "h3": true, "h4": true,
	"h5": true, "h6": true, "blockquote": true, "hr": true, "table": true, "thead": true, "tbody": true, "tr": true,
	"th": true, "td": true, "del": true, "sup": true, "sub": true}

var void = map[string]bool{"br": true, "hr": true}

func rename(tag string) string {
	switch tag {
	case "b":
		return "strong"
	case "i":
		return "em"
	}
	return tag
}

// CleanHTML keeps HTML from outside to simple formatting tags; links keep only an http(s), mailto or local href.
func CleanHTML(text string) string {
	z := html.NewTokenizer(strings.NewReader(text))
	var out strings.Builder
	skip := 0 // inside <script> or <style>
	start := func(tok html.Token) {
		tag := tok.Data
		if tag == "script" || tag == "style" {
			skip++
			return
		}
		if !allowed[tag] || skip > 0 {
			return
		}
		if tag == "a" {
			href := ""
			for _, a := range tok.Attr {
				if a.Key == "href" {
					href = a.Val
					break
				}
			}
			if SafeURL(href) {
				out.WriteString(`<a href="` + Esc(href) + `" rel="noopener">`)
			} else {
				out.WriteString("<a>")
			}
			return
		}
		out.WriteString("<" + rename(tag) + ">")
	}
	end := func(tag string) {
		if tag == "script" || tag == "style" {
			skip = max(0, skip-1)
			return
		}
		if !allowed[tag] || void[tag] || skip > 0 {
			return
		}
		out.WriteString("</" + rename(tag) + ">")
	}
	for {
		switch z.Next() {
		case html.ErrorToken:
			return strings.TrimSpace(out.String())
		case html.StartTagToken:
			start(z.Token())
		case html.SelfClosingTagToken:
			tok := z.Token()
			start(tok)
			end(tok.Data)
		case html.EndTagToken:
			end(z.Token().Data)
		case html.TextToken:
			if skip == 0 {
				out.WriteString(Esc(z.Token().Data))
			}
		}
	}
}
