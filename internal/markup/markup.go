// Package markup turns the addons' READMEs (the subset of Markdown they use: headings, paragraphs, nested lists,
// fenced code, tables, quotes, links, images, emphasis, inline code) into HTML, and cleans the HTML of GitHub's
// release notes down to an allow-list. Everything from outside is escaped or cleaned before it reaches a page.
package markup

import (
	"fmt"
	"html"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var safeURL = regexp.MustCompile(`(?i)^(https?:|mailto:|#|/)`)

// SafeURL reports whether a link may go into a page: http(s), mailto, a fragment or a path on the site.
func SafeURL(u string) bool { return safeURL.MatchString(u) }

var escaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&#x27;")

// Esc escapes text for HTML, quotes too (as Python's html.escape).
func Esc(text string) string { return escaper.Replace(text) }

var (
	tagRe     = regexp.MustCompile(`<[^>]+>`)
	notWordRe = regexp.MustCompile(`[^\p{L}\p{N}_\- ]`)
)

// Slug is a heading's id: its text without tags, lowercased, only word characters, dashes and spaces, spaces as
// dashes.
func Slug(text string) string {
	s := strings.ToLower(tagRe.ReplaceAllString(text, ""))
	s = strings.ReplaceAll(strings.TrimSpace(notWordRe.ReplaceAllString(s, "")), " ", "-")
	if s == "" {
		return "section"
	}
	return s
}

// Links says where a README's relative links and images point: its file on GitHub, its raw bytes.
type Links struct {
	blob, raw string
}

// NewLinks is the link resolver of a repository's README; an empty repo leaves relative links as they are.
func NewLinks(repo, branch string) Links {
	if repo == "" {
		return Links{}
	}
	return Links{blob: "https://github.com/" + repo + "/blob/" + branch + "/",
		raw: "https://raw.githubusercontent.com/" + repo + "/" + branch + "/"}
}

var schemeRe = regexp.MustCompile(`(?i)^[a-z][a-z0-9+.-]*:`)

func (l Links) resolve(u string, image bool) string {
	u = strings.TrimSpace(u)
	if strings.HasPrefix(u, "#") || schemeRe.MatchString(u) {
		return u
	}
	base := l.blob
	if image {
		base = l.raw
	}
	if base == "" {
		return u
	}
	b, err := url.Parse(base)
	if err != nil {
		return u
	}
	r, err := url.Parse(u)
	if err != nil {
		return u
	}
	return b.ResolveReference(r).String()
}

var (
	imageRe  = regexp.MustCompile(`!\[([^\]]*)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	linkRe   = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	autoRe   = regexp.MustCompile(`<(https?://[^>\s]+)>`)
	strongRe = regexp.MustCompile(`\*\*(.+?)\*\*`)
	tagPhRe  = regexp.MustCompile("\x01(\\d+)\x01")
	codePhRe = regexp.MustCompile("\x00(\\d+)\x00")
)

// replaceFunc is regexp.ReplaceAllStringFunc with the submatches.
func replaceFunc(re *regexp.Regexp, s string, f func(m []string) string) string {
	var b strings.Builder
	last := 0
	for _, idx := range re.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(s[last:idx[0]])
		m := make([]string, len(idx)/2)
		for i := range m {
			if idx[2*i] >= 0 {
				m[i] = s[idx[2*i]:idx[2*i+1]]
			}
		}
		b.WriteString(f(m))
		last = idx[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// codeSpans replaces each `code` span (as Python's re.sub(r"(`+)(.+?)\1", ...) finds them) with what keep returns.
func codeSpans(s string, keep func(code string) string) string {
	var b strings.Builder
	i, last := 0, 0
	for i < len(s) {
		if s[i] != '`' {
			i++
			continue
		}
		run := 0
		for i+run < len(s) && s[i+run] == '`' {
			run++
		}
		matched := false
		for n := run; n >= 1 && !matched; n-- {
			fence := strings.Repeat("`", n)
			start := i + n
			// the shortest content (at least one character, no newline) followed by the same run
			for j := start + 1; j <= len(s)-n; j++ {
				if strings.IndexByte(s[start:j], '\n') >= 0 {
					break
				}
				if s[j:j+n] == fence {
					// (the first character of the content can't be a newline either)
					b.WriteString(s[last:i])
					b.WriteString(keep(s[start:j]))
					i, last = j+n, j+n
					matched = true
					break
				}
			}
		}
		if !matched {
			i++
		}
	}
	b.WriteString(s[last:])
	return b.String()
}

func isWord(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r) }

func isSpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

// emphasis replaces mark-delimited spans as Python's
// re.sub(r"(?<![\w*])\*(?!\s)(.+?)(?<!\s)\*(?![\w*])", r"<em>\1</em>", text) does (with mark _ and without the *
// in the lookarounds).
func emphasis(s string, mark rune) string {
	rs := []rune(s)
	blocked := func(r rune) bool { return isWord(r) || (mark == '*' && r == '*') }
	var b strings.Builder
	i, last := 0, 0
	for i < len(rs) {
		if rs[i] != mark || (i > 0 && blocked(rs[i-1])) || i+1 >= len(rs) || isSpace(rs[i+1]) {
			i++
			continue
		}
		end := -1
		for j := i + 2; j < len(rs); j++ {
			if rs[j-1] == '\n' {
				break
			}
			if rs[j] == mark && !isSpace(rs[j-1]) && (j+1 >= len(rs) || !blocked(rs[j+1])) {
				end = j
				break
			}
		}
		if rs[i+1] == '\n' || end < 0 {
			i++
			continue
		}
		b.WriteString(string(rs[last:i]))
		b.WriteString("<em>" + string(rs[i+1:end]) + "</em>")
		i, last = end+1, end+1
	}
	b.WriteString(string(rs[last:]))
	return b.String()
}

// Inline is one line's inline markdown, HTML-escaped.
func Inline(text string, links Links) string {
	var codes []string
	text = codeSpans(text, func(code string) string {
		codes = append(codes, "<code>"+Esc(code)+"</code>")
		return fmt.Sprintf("\x00%d\x00", len(codes)-1)
	})
	var tags []string
	keep := func(tag string) string {
		tags = append(tags, tag)
		return fmt.Sprintf("\x01%d\x01", len(tags)-1)
	}
	text = replaceFunc(imageRe, text, func(m []string) string {
		u := links.resolve(m[2], true)
		if !SafeURL(u) {
			return Esc(m[1])
		}
		return keep(fmt.Sprintf(`<img src="%s" alt="%s" loading="lazy">`, Esc(u), Esc(m[1])))
	})
	text = replaceFunc(linkRe, text, func(m []string) string {
		u := links.resolve(m[2], false)
		if !SafeURL(u) {
			return m[1]
		}
		ext := ""
		if strings.HasPrefix(u, "http") {
			ext = ` rel="noopener"`
		}
		return keep(fmt.Sprintf(`<a href="%s"%s>`, Esc(u), ext)) + m[1] + keep("</a>")
	})
	text = replaceFunc(autoRe, text, func(m []string) string {
		return keep(fmt.Sprintf(`<a href="%s" rel="noopener">%s</a>`, Esc(m[1]), Esc(m[1])))
	})
	text = Esc(text)
	text = strongRe.ReplaceAllString(text, "<strong>$1</strong>")
	text = emphasis(text, '*')
	text = emphasis(text, '_')
	text = replaceFunc(tagPhRe, text, func(m []string) string {
		n, _ := strconv.Atoi(m[1])
		return tags[n]
	})
	return replaceFunc(codePhRe, text, func(m []string) string {
		n, _ := strconv.Atoi(m[1])
		return codes[n]
	})
}

var listItem = regexp.MustCompile(`^(\s*)([-*+]|\d+[.)])\s+(.*)$`)

type item struct {
	indent  int
	ordered bool
	text    string
}

func renderList(lines []string, links Links) string {
	var items []*item
	for _, line := range lines {
		if m := listItem.FindStringSubmatch(line); m != nil {
			items = append(items, &item{len(m[1]), m[2][0] >= '0' && m[2][0] <= '9', m[3]})
		} else if len(items) > 0 && strings.TrimSpace(line) != "" {
			items[len(items)-1].text += " " + strings.TrimSpace(line)
		}
	}
	type open struct {
		indent  int
		ordered bool
	}
	var out []string
	var stack []open
	closeTag := func(o open) string {
		if o.ordered {
			return "</li></ol>"
		}
		return "</li></ul>"
	}
	openTag := func(ordered bool) string {
		if ordered {
			return "<ol>"
		}
		return "<ul>"
	}
	for _, it := range items {
		if len(stack) > 0 && it.indent > stack[len(stack)-1].indent {
			out = append(out, openTag(it.ordered)) // (inside the item still open)
			stack = append(stack, open{it.indent, it.ordered})
		} else {
			for len(stack) > 0 && it.indent < stack[len(stack)-1].indent {
				out = append(out, closeTag(stack[len(stack)-1]))
				stack = stack[:len(stack)-1]
			}
			if len(stack) > 0 {
				out = append(out, "</li>")
			} else {
				out = append(out, openTag(it.ordered))
				stack = append(stack, open{it.indent, it.ordered})
			}
		}
		out = append(out, "<li>"+Inline(it.text, links))
	}
	for len(stack) > 0 {
		out = append(out, closeTag(stack[len(stack)-1]))
		stack = stack[:len(stack)-1]
	}
	return strings.Join(out, "")
}

// splitRow is a table row's cells: split at the | that are not escaped as \|.
func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, `\|`) {
		line = line[:len(line)-1]
	}
	var cells []string
	start := 0
	for i := 0; i < len(line); i++ {
		if line[i] == '|' && (i == 0 || line[i-1] != '\\') {
			cells = append(cells, line[start:i])
			start = i + 1
		}
	}
	cells = append(cells, line[start:])
	for i, c := range cells {
		cells[i] = strings.ReplaceAll(strings.TrimSpace(c), `\|`, "|")
	}
	return cells
}

var (
	fenceRe   = regexp.MustCompile("^(`{3,}|~{3,})\\s*([\\w+-]*)")
	headingRe = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	hrRe      = regexp.MustCompile(`^(-{3,}|\*{3,}|_{3,})$`)
	tableSep  = regexp.MustCompile(`^\|?\s*:?-{2,}`)
	quoteRe   = regexp.MustCompile(`^\s*>\s?`)
	paraStop  = regexp.MustCompile("^(#{1,6}\\s|`{3,}|~{3,}|>|\\|)")
)

// Markdown is the HTML of a markdown text; headings go shift levels down (a README's # becomes <h2> with shift 1).
func Markdown(text, repo, branch string, shift int) string {
	links := NewLinks(repo, branch)
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []string
	i := 0
	for i < len(lines) {
		line := lines[i]
		stripped := strings.TrimSpace(line)
		if stripped == "" {
			i++
			continue
		}
		if m := fenceRe.FindStringSubmatch(stripped); m != nil {
			fence := m[1]
			var body []string
			i++
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), fence) {
				body = append(body, lines[i])
				i++
			}
			i++
			cls := ""
			if m[2] != "" {
				cls = ` class="language-` + Esc(m[2]) + `"`
			}
			out = append(out, fmt.Sprintf("<pre><code%s>%s</code></pre>", cls, Esc(strings.Join(body, "\n"))))
			continue
		}
		if m := headingRe.FindStringSubmatch(stripped); m != nil {
			level := min(6, len(m[1])+shift)
			body := Inline(m[2], links)
			out = append(out, fmt.Sprintf(`<h%d id="%s">%s</h%d>`, level, Slug(body), body, level))
			i++
			continue
		}
		if hrRe.MatchString(stripped) {
			out = append(out, "<hr>")
			i++
			continue
		}
		if strings.HasPrefix(stripped, "|") && i+1 < len(lines) && tableSep.MatchString(strings.TrimSpace(lines[i+1])) {
			head := splitRow(stripped)
			i += 2
			var rows [][]string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
				rows = append(rows, splitRow(lines[i]))
				i++
			}
			var t strings.Builder
			t.WriteString(`<div class="table"><table><thead><tr>`)
			for _, c := range head {
				t.WriteString("<th>" + Inline(c, links) + "</th>")
			}
			t.WriteString("</tr></thead><tbody>")
			for _, row := range rows {
				t.WriteString("<tr>")
				for _, c := range row {
					t.WriteString("<td>" + Inline(c, links) + "</td>")
				}
				t.WriteString("</tr>")
			}
			t.WriteString("</tbody></table></div>")
			out = append(out, t.String())
			continue
		}
		if strings.HasPrefix(stripped, ">") {
			var quote []string
			for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">") {
				quote = append(quote, quoteRe.ReplaceAllString(lines[i], ""))
				i++
			}
			out = append(out, "<blockquote>"+Markdown(strings.Join(quote, "\n"), repo, branch, shift)+"</blockquote>")
			continue
		}
		if listItem.MatchString(line) {
			var block []string
			for i < len(lines) {
				cur := lines[i]
				if strings.TrimSpace(cur) == "" {
					next := ""
					if i+1 < len(lines) {
						next = lines[i+1]
					}
					if listItem.MatchString(next) || (strings.HasPrefix(next, "  ") && strings.TrimSpace(next) != "") {
						i++
						continue
					}
					break
				}
				if !(listItem.MatchString(cur) || strings.HasPrefix(cur, " ") || strings.HasPrefix(cur, "\t")) && len(block) > 0 {
					break
				}
				block = append(block, strings.ReplaceAll(cur, "\t", "    "))
				i++
			}
			out = append(out, renderList(block, links))
			continue
		}
		var para []string
		for i < len(lines) && strings.TrimSpace(lines[i]) != "" && !paraStop.MatchString(strings.TrimSpace(lines[i])) &&
			!listItem.MatchString(lines[i]) {
			para = append(para, strings.TrimSpace(lines[i]))
			i++
		}
		if len(para) == 0 { // (a line no rule above took: a lone "|", say)
			para = append(para, stripped)
			i++
		}
		out = append(out, "<p>"+Inline(strings.Join(para, " "), links)+"</p>")
	}
	return strings.Join(out, "\n")
}

var (
	liRe      = regexp.MustCompile(`<li>`)
	blockEnd  = regexp.MustCompile(`</(p|ul|ol|h\d|pre|blockquote|tr)>`)
	manyLines = regexp.MustCompile(`\n{3,}`)
)

// HTMLToText is the plain text of HTML (release notes for the text endpoints): list items as "- " lines.
func HTMLToText(text string) string {
	text = liRe.ReplaceAllString(text, "\n- ")
	text = blockEnd.ReplaceAllString(text, "\n")
	text = tagRe.ReplaceAllString(text, "")
	text = html.UnescapeString(text)
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1] // (as Python's splitlines)
	}
	for i, l := range lines {
		lines[i] = strings.TrimRightFunc(l, isSpace)
	}
	return strings.TrimFunc(manyLines.ReplaceAllString(strings.Join(lines, "\n"), "\n\n"), isSpace)
}

// ValidUTF8 is s with each invalid byte replaced by U+FFFD (as Python's decode with "replace").
func ValidUTF8(b []byte) string {
	if utf8.Valid(b) {
		return string(b)
	}
	var sb strings.Builder
	for len(b) > 0 {
		r, n := utf8.DecodeRune(b)
		if r == utf8.RuneError && n == 1 {
			sb.WriteRune(utf8.RuneError)
		} else {
			sb.Write(b[:n])
		}
		b = b[n:]
	}
	return sb.String()
}
