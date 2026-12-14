"""Markdown to HTML for the addons' READMEs (the subset they use: headings, paragraphs, nested lists, fenced code,
tables, quotes, links, images, emphasis, inline code), and an allow-list cleaner for the HTML of GitHub's release
notes. Everything from outside is escaped or cleaned before it reaches a page."""

import html
import re
from html.parser import HTMLParser
from urllib.parse import urljoin

SAFE_URL = re.compile(r"^(https?:|mailto:|#|/)", re.I)


def esc(text):
    return html.escape(text or "", quote=True)


def slug(text):
    s = re.sub(r"<[^>]+>", "", text).lower()
    s = re.sub(r"[^\w\- ]", "", s, flags=re.U).strip().replace(" ", "-")
    return s or "section"


class Links:
    """Where a README's relative links and images point: its file on GitHub, its raw bytes."""

    def __init__(self, repo=None, branch="main"):
        self.blob = "https://github.com/%s/blob/%s/" % (repo, branch) if repo else None
        self.raw = "https://raw.githubusercontent.com/%s/%s/" % (repo, branch) if repo else None

    def resolve(self, url, image=False):
        url = url.strip()
        if url.startswith("#") or re.match(r"^[a-z][a-z0-9+.-]*:", url, re.I):
            return url
        base = self.raw if image else self.blob
        return urljoin(base, url) if base else url


def inline(text, links):
    """One line's inline markdown, HTML-escaped."""
    codes = []

    def keep_code(m):
        codes.append("<code>%s</code>" % esc(m.group(2)))
        return "\x00%d\x00" % (len(codes) - 1)

    text = re.sub(r"(`+)(.+?)\1", keep_code, text)
    tags = []

    def keep(tag):
        tags.append(tag)
        return "\x01%d\x01" % (len(tags) - 1)

    def image(m):
        url = links.resolve(m.group(2), image=True)
        if not SAFE_URL.match(url):
            return esc(m.group(1))
        return keep('<img src="%s" alt="%s" loading="lazy">' % (esc(url), esc(m.group(1))))

    def link(m):
        url = links.resolve(m.group(2))
        label = m.group(1)
        if not SAFE_URL.match(url):
            return label
        ext = ' rel="noopener"' if url.startswith("http") else ""
        return keep('<a href="%s"%s>' % (esc(url), ext)) + label + keep("</a>")

    def auto(m):
        url = m.group(1)
        return keep('<a href="%s" rel="noopener">%s</a>' % (esc(url), esc(url)))

    text = re.sub(r"!\[([^\]]*)\]\(([^)\s]+)(?:\s+\"[^\"]*\")?\)", image, text)
    text = re.sub(r"\[([^\]]+)\]\(([^)\s]+)(?:\s+\"[^\"]*\")?\)", link, text)
    text = re.sub(r"<(https?://[^>\s]+)>", auto, text)
    text = esc(text)
    text = re.sub(r"\*\*(.+?)\*\*", r"<strong>\1</strong>", text)
    text = re.sub(r"(?<![\w*])\*(?!\s)(.+?)(?<!\s)\*(?![\w*])", r"<em>\1</em>", text)
    text = re.sub(r"(?<![\w])_(?!\s)(.+?)(?<!\s)_(?![\w])", r"<em>\1</em>", text)
    text = re.sub(r"\x01(\d+)\x01", lambda m: tags[int(m.group(1))], text)
    return re.sub(r"\x00(\d+)\x00", lambda m: codes[int(m.group(1))], text)


LIST_ITEM = re.compile(r"^(\s*)([-*+]|\d+[.)])\s+(.*)$")


def render_list(lines, links):
    """A list block (its lines, indentation kept) as nested <ul>/<ol>."""
    items = []  # [indent, ordered, text]
    for line in lines:
        m = LIST_ITEM.match(line)
        if m:
            items.append([len(m.group(1)), m.group(2)[0].isdigit(), m.group(3)])
        elif items and line.strip():
            items[-1][2] += " " + line.strip()
    out, stack = [], []  # stack: (indent, ordered) of the lists open
    for indent, ordered, text in items:
        if stack and indent > stack[-1][0]:
            out.append("<ol>" if ordered else "<ul>")  # (inside the item still open)
            stack.append((indent, ordered))
        else:
            while stack and indent < stack[-1][0]:
                out.append("</li></ol>" if stack[-1][1] else "</li></ul>")
                stack.pop()
            if stack:
                out.append("</li>")
            else:
                out.append("<ol>" if ordered else "<ul>")
                stack.append((indent, ordered))
        out.append("<li>" + inline(text, links))
    while stack:
        out.append("</li></ol>" if stack[-1][1] else "</li></ul>")
        stack.pop()
    return "".join(out)


def split_row(line):
    line = line.strip()
    if line.startswith("|"):
        line = line[1:]
    if line.endswith("|") and not line.endswith("\\|"):
        line = line[:-1]
    cells = re.split(r"(?<!\\)\|", line)
    return [c.strip().replace("\\|", "|") for c in cells]


def markdown(text, repo=None, branch="main", shift=0):
    """HTML of a markdown text; headings go `shift` levels down (a README's # becomes <h2> with shift 1)."""
    links = Links(repo, branch)
    lines = (text or "").replace("\r\n", "\n").split("\n")
    out = []
    i = 0
    while i < len(lines):
        line = lines[i]
        stripped = line.strip()
        if not stripped:
            i += 1
            continue
        m = re.match(r"^(`{3,}|~{3,})\s*([\w+-]*)", stripped)
        if m:
            fence = m.group(1)
            body = []
            i += 1
            while i < len(lines) and not lines[i].strip().startswith(fence):
                body.append(lines[i])
                i += 1
            i += 1
            cls = ' class="language-%s"' % esc(m.group(2)) if m.group(2) else ""
            out.append("<pre><code%s>%s</code></pre>" % (cls, esc("\n".join(body))))
            continue
        m = re.match(r"^(#{1,6})\s+(.*?)\s*#*\s*$", stripped)
        if m:
            level = min(6, len(m.group(1)) + shift)
            body = inline(m.group(2), links)
            out.append('<h%d id="%s">%s</h%d>' % (level, slug(body), body, level))
            i += 1
            continue
        if re.match(r"^(-{3,}|\*{3,}|_{3,})$", stripped):
            out.append("<hr>")
            i += 1
            continue
        if stripped.startswith("|") and i + 1 < len(lines) and re.match(r"^\|?\s*:?-{2,}", lines[i + 1].strip()):
            head = split_row(stripped)
            i += 2
            rows = []
            while i < len(lines) and lines[i].strip().startswith("|"):
                rows.append(split_row(lines[i]))
                i += 1
            table = ["<div class=\"table\"><table><thead><tr>"]
            table += ["<th>%s</th>" % inline(c, links) for c in head]
            table.append("</tr></thead><tbody>")
            for row in rows:
                table.append("<tr>" + "".join("<td>%s</td>" % inline(c, links) for c in row) + "</tr>")
            table.append("</tbody></table></div>")
            out.append("".join(table))
            continue
        if stripped.startswith(">"):
            quote = []
            while i < len(lines) and lines[i].strip().startswith(">"):
                quote.append(re.sub(r"^\s*>\s?", "", lines[i]))
                i += 1
            out.append("<blockquote>%s</blockquote>" % markdown("\n".join(quote), repo, branch, shift))
            continue
        if LIST_ITEM.match(line):
            block = []
            while i < len(lines):
                cur = lines[i]
                if not cur.strip():
                    nxt = lines[i + 1] if i + 1 < len(lines) else ""
                    if LIST_ITEM.match(nxt) or (nxt.startswith("  ") and nxt.strip()):
                        i += 1
                        continue
                    break
                if not (LIST_ITEM.match(cur) or cur.startswith(" ") or cur.startswith("\t")) and block:
                    break
                block.append(cur.replace("\t", "    "))
                i += 1
            out.append(render_list(block, links))
            continue
        para = []
        while i < len(lines) and lines[i].strip() and not re.match(r"^(#{1,6}\s|`{3,}|~{3,}|>|\|)", lines[i].strip()) \
                and not LIST_ITEM.match(lines[i]):
            para.append(lines[i].strip())
            i += 1
        if not para:  # (a line no rule above took: a lone "|", say)
            para.append(stripped)
            i += 1
        out.append("<p>%s</p>" % inline(" ".join(para), links))
    return "\n".join(out)


ALLOWED = {"p", "br", "ul", "ol", "li", "strong", "b", "em", "i", "code", "pre", "a", "h1", "h2", "h3", "h4", "h5",
           "h6", "blockquote", "hr", "table", "thead", "tbody", "tr", "th", "td", "del", "sup", "sub"}
VOID = {"br", "hr"}


class Cleaner(HTMLParser):
    def __init__(self):
        super().__init__(convert_charrefs=True)
        self.out = []
        self.skip = 0  # inside <script> or <style>

    def handle_starttag(self, tag, attrs):
        if tag in ("script", "style"):
            self.skip += 1
            return
        if tag not in ALLOWED or self.skip:
            return
        if tag == "a":
            href = dict(attrs).get("href") or ""
            if SAFE_URL.match(href):
                self.out.append('<a href="%s" rel="noopener">' % esc(href))
            else:
                self.out.append("<a>")
            return
        tag = {"b": "strong", "i": "em"}.get(tag, tag)
        self.out.append("<%s>" % tag)

    def handle_endtag(self, tag):
        if tag in ("script", "style"):
            self.skip = max(0, self.skip - 1)
            return
        if tag not in ALLOWED or tag in VOID or self.skip:
            return
        tag = {"b": "strong", "i": "em"}.get(tag, tag)
        self.out.append("</%s>" % tag)

    def handle_data(self, data):
        if not self.skip:
            self.out.append(esc(data))


def clean_html(text):
    """HTML from outside, kept to simple formatting tags; links keep only an http(s), mailto or local href."""
    c = Cleaner()
    c.feed(text or "")
    c.close()
    return "".join(c.out).strip()


def html_to_text(text):
    """Plain text of HTML (release notes for the text endpoints): list items as "- " lines."""
    text = re.sub(r"<li>", "\n- ", text or "")
    text = re.sub(r"</(p|ul|ol|h\d|pre|blockquote|tr)>", "\n", text)
    text = re.sub(r"<[^>]+>", "", text)
    text = html.unescape(text)
    return re.sub(r"\n{3,}", "\n\n", "\n".join(l.rstrip() for l in text.splitlines())).strip()
