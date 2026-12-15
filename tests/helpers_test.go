// Package tests are the offline tests: the markdown, the pages, the MCP server, the HTTP routes, uploads and the
// portal, over tests/fixture/snapshot.json. They are built into one test binary (go test -c ./tests), which the
// launcher runs inside the live pod before it switches to new code. Run: go test ./...
package tests

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"io"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/Danpiel/wowf-catalog/internal/catalog"
	"github.com/Danpiel/wowf-catalog/tests/fixture"
)

// tinyPNG is a 1x1 PNG, made here.
func tinyPNG() []byte {
	chunk := func(kind string, data []byte) []byte {
		var b bytes.Buffer
		binary.Write(&b, binary.BigEndian, uint32(len(data)))
		b.WriteString(kind)
		b.Write(data)
		binary.Write(&b, binary.BigEndian, crc32.ChecksumIEEE(append([]byte(kind), data...)))
		return b.Bytes()
	}
	var ihdr bytes.Buffer
	binary.Write(&ihdr, binary.BigEndian, struct {
		W, H                                 uint32
		Depth, Color, Compress, Filter, Lace uint8
	}{1, 1, 8, 6, 0, 0, 0})
	var idat bytes.Buffer
	zw := zlib.NewWriter(&idat)
	zw.Write([]byte{0x00, 0xe6, 0xb8, 0x5c, 0xff})
	zw.Close()
	out := append([]byte{}, catalog.PNGMagic...)
	out = append(out, chunk("IHDR", ihdr.Bytes())...)
	out = append(out, chunk("IDAT", idat.Bytes())...)
	return append(out, chunk("IEND", nil)...)
}

var logoPNG = tinyPNG()

// snapshot is the fixture with a logo on dMouseOverCasts (the fixture was read before the catalog took logos;
// the others stay without). Each call is a fresh copy.
func snapshot() *catalog.Snapshot {
	s := fixture.Snapshot()
	for _, a := range s.Addons {
		if a.Name == "dMouseOverCasts" {
			a.Logo = "0123456789ab"
			a.LogoPNG = base64.StdEncoding.EncodeToString(logoPNG)
		}
	}
	return s
}

var snap = snapshot()

func upload(s *catalog.Snapshot) *catalog.Addon {
	for _, a := range s.Addons {
		if a.Source == "upload" {
			return a
		}
	}
	panic("the fixture has no uploaded addon")
}

func find(s *catalog.Snapshot, name string) *catalog.Addon {
	a := s.Find(name)
	if a == nil {
		panic("no addon " + name)
	}
	return a
}

func has(t *testing.T, text, want string, context ...any) {
	t.Helper()
	if !strings.Contains(text, want) {
		t.Errorf("%v: missing %q", context, want)
	}
}

func hasNot(t *testing.T, text, unwanted string, context ...any) {
	t.Helper()
	if strings.Contains(text, unwanted) {
		t.Errorf("%v: unexpected %q", context, unwanted)
	}
}

func equal[T comparable](t *testing.T, got, want T, context ...any) {
	t.Helper()
	if got != want {
		t.Errorf("%v: got %v, want %v", context, got, want)
	}
}

// generic is v as encoding/json reads it back (maps, slices, float64).
func generic(t *testing.T, v any) any {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var out any
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func jsonText(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

var ldRe = regexp.MustCompile(`(?s)<script type="application/ld\+json">(.*?)</script>`)

func jsonLD(t *testing.T, page string) map[string]any {
	t.Helper()
	m := ldRe.FindStringSubmatch(page)
	if m == nil {
		t.Fatal("no JSON-LD")
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(strings.ReplaceAll(m[1], `<\/`, "</")), &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// noRedirects is a client that shows redirects instead of following them, and asks for gzip only when a test does.
var noRedirects = &http.Client{Transport: &http.Transport{DisableCompression: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

type response struct {
	*http.Response
	body string
}

func do(t *testing.T, client *http.Client, method, url string, body io.Reader, headers map[string]string) response {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		if strings.EqualFold(k, "Host") {
			req.Host = v
		} else {
			req.Header.Set(k, v)
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Header.Get("Content-Encoding") == "gzip" {
		zr, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		if data, err = io.ReadAll(zr); err != nil {
			t.Fatal(err)
		}
	}
	return response{resp, string(data)}
}
