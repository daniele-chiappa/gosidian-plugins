package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// The references of the app: the plugin, ZeppBridge with its license and
// notice, the Go modules of the server. The page bundles no library: its
// script is the plugin's own.

const aboutStyle = `body{font:14px/1.5 system-ui,sans-serif;margin:1rem;max-width:60rem}` +
	`table{border-collapse:collapse;margin:.25rem 0 1rem}td,th{padding:.1rem 1rem .1rem 0;text-align:left;vertical-align:top}` +
	`pre{white-space:pre-wrap;font-size:12px}summary{cursor:pointer;margin:.5rem 0}h2{font-size:1.1rem;margin-top:1.5rem}`

var aboutPage = template.Must(template.New("about").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="color-scheme" content="light dark">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>References</title>
<style>{{.Style}}</style>
</head>
<body>
<h1>References</h1>
<p>A watch's health and training data in gosidian, a plugin of
<a href="https://github.com/daniele-chiappa/gosidian-plugins" target="_blank" rel="noopener">gosidian-plugins</a>,
under the MIT License. The data are synced from Zepp and read with
<a href="https://github.com/lingcang728/ZeppBridge" target="_blank" rel="noopener">ZeppBridge</a>{{if .Upstream}} {{.Upstream}}{{end}},
an independent open-source project (MIT), not a product of Zepp; Zepp and Amazfit are marks of their owners.</p>

<h2>ZeppBridge</h2>
{{range .Texts}}<details><summary>{{.Name}}</summary><pre>{{.Text}}</pre></details>
{{end}}
<h2>Go modules in the server ({{len .Modules}})</h2>
<table><tr><th>Module</th><th>Version</th></tr>
{{range .Modules}}<tr><td>{{.Name}}</td><td>{{.Version}}</td></tr>
{{end}}</table>
<p>The page bundles no library. The image holds every license text under /licenses.</p>
</body>
</html>
`))

type aboutText struct{ Name, Text string }

type aboutModule struct{ Name, Version string }

// About serves the references, made once at start.
type About struct {
	page []byte
	csp  string
}

// OpenAbout reads the licenses the image keeps in dir.
func OpenAbout(dir, upstream string, ancestors []string) (*About, error) {
	data := struct {
		Style    template.CSS
		Upstream string
		Texts    []aboutText
		Modules  []aboutModule
	}{Style: aboutStyle, Upstream: upstream}
	for _, name := range []string{"ZeppBridge-LICENSE.txt", "ZeppBridge-NOTICE.txt", "Apache-2.0.txt", "THIRD_PARTY_NOTICES.md"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, fmt.Errorf("the licenses: %w", err)
		}
		data.Texts = append(data.Texts, aboutText{Name: name, Text: string(b)})
	}
	mods, err := os.ReadFile(filepath.Join(dir, "go-modules", "INDEX"))
	if err != nil {
		return nil, fmt.Errorf("the licenses of the Go modules: %w", err)
	}
	for _, line := range strings.Split(string(mods), "\n") {
		if f := strings.Fields(line); len(f) >= 2 {
			data.Modules = append(data.Modules, aboutModule{Name: f[0], Version: f[1]})
		}
	}
	var page bytes.Buffer
	if err := aboutPage.Execute(&page, data); err != nil {
		return nil, err
	}
	h := sha256.Sum256([]byte(aboutStyle))
	return &About{page: page.Bytes(), csp: "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(h[:]) +
		"'; base-uri 'none'; form-action 'none'; frame-ancestors " + strings.Join(ancestors, " ")}, nil
}

// ServeHTTP serves the references.
func (a *About) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", a.csp)
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodGet {
		_, _ = w.Write(a.page)
	}
}
