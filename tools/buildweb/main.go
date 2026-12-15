// Command buildweb bundles the islands' TypeScript (web/src) with the vendored Preact (web/vendor/node_modules)
// into web/static/app.js, with esbuild's Go API: no Node.js, no npm. Run it as go generate ./web after changing
// web/src; the bundle is committed, and CI runs buildweb -check to see that it matches its sources.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/evanw/esbuild/pkg/api"
)

const banner = "// Built by tools/buildweb from web/src (go generate ./web): do not edit.\n" +
	"// Preact and @preact/signals: MIT License, Copyright (c) 2015-present Jason Miller and the Preact team."

func main() {
	check := flag.Bool("check", false, "only report whether web/static/app.js matches web/src")
	flag.Parse()
	root, err := moduleRoot()
	if err != nil {
		fail(err)
	}
	out, err := build(root)
	if err != nil {
		fail(err)
	}
	target := filepath.Join(root, "web", "static", "app.js")
	if *check {
		old, _ := os.ReadFile(target)
		if !bytes.Equal(old, out) {
			fail(errors.New("web/static/app.js is not built from the current web/src: run go generate ./web and commit it"))
		}
		fmt.Println("web/static/app.js is up to date")
		return
	}
	if err := os.WriteFile(target, out, 0o644); err != nil {
		fail(err)
	}
	fmt.Printf("web/static/app.js: %d bytes\n", len(out))
}

func build(root string) ([]byte, error) {
	result := api.Build(api.BuildOptions{
		AbsWorkingDir:     root,
		EntryPoints:       []string{filepath.Join("web", "src", "main.tsx")},
		Bundle:            true,
		Write:             false,
		Outfile:           filepath.Join("web", "static", "app.js"),
		Format:            api.FormatESModule,
		Platform:          api.PlatformBrowser,
		Target:            api.ES2020,
		MinifyWhitespace:  true,
		MinifyIdentifiers: true,
		MinifySyntax:      true,
		Charset:           api.CharsetUTF8,
		LegalComments:     api.LegalCommentsNone,
		JSX:               api.JSXAutomatic,
		JSXImportSource:   "preact",
		NodePaths:         []string{filepath.Join(root, "web", "vendor", "node_modules")},
		Banner:            map[string]string{"js": banner},
		Tsconfig:          filepath.Join("web", "tsconfig.json"),
		LogLevel:          api.LogLevelWarning,
	})
	if len(result.Errors) > 0 {
		var msgs []string
		for _, m := range result.Errors {
			where := ""
			if m.Location != nil {
				where = fmt.Sprintf("%s:%d:%d: ", m.Location.File, m.Location.Line, m.Location.Column)
			}
			msgs = append(msgs, where+m.Text)
		}
		return nil, errors.New(strings.Join(msgs, "\n"))
	}
	for _, f := range result.OutputFiles {
		if strings.HasSuffix(f.Path, ".js") {
			return f.Contents, nil
		}
	}
	return nil, errors.New("esbuild wrote no .js file")
}

// moduleRoot is the folder of go.mod, from the current folder up (go generate runs in web/).
func moduleRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("no go.mod above the current folder")
		}
		dir = parent
	}
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "buildweb:", err)
	os.Exit(1)
}
