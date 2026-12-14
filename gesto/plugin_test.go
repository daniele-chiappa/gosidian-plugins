package main

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

// newPlugin is a plugin on the fake gesto and a small web package.
func newPlugin(t *testing.T) (*Plugin, string) {
	t.Helper()
	bin, err := filepath.Abs("testdata/fake-gesto")
	if err != nil {
		t.Fatal(err)
	}
	web := t.TempDir()
	for name, body := range map[string]string{
		"app/index.html": "<!doctype html><title>Gesto</title>", "pkg/full/gesto_web_bg.wasm": "\x00asm",
		"pkg/full/gesto_web_bg.wasm.br": "brotli", "assets/.secret": "no", "examples/squat.md": "# Squat",
		"app/about.html": "<!doctype html><title>Riferimenti</title>", "licenses/crates/x-1.0/LICENSE-MIT": "MIT License",
	} {
		p := filepath.Join(web, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	log := filepath.Join(t.TempDir(), "calls")
	t.Setenv("FAKE_LOG", log)
	p := &Plugin{
		gesto: &Gesto{Bin: bin, Timeout: 2 * time.Second, renders: make(chan struct{}, 1), MaxPixels: 1000},
		token: "secret", web: web, log: slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	if err := p.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	return p, log
}

func call(args map[string]any) mcp.CallToolRequest {
	var req mcp.CallToolRequest
	req.Params.Arguments = args
	return req
}

func text(t *testing.T, r *mcp.CallToolResult) string {
	t.Helper()
	for _, c := range r.Content {
		if tc, ok := c.(mcp.TextContent); ok {
			return tc.Text
		}
	}
	t.Fatalf("no text in %+v", r.Content)
	return ""
}

func TestManifestOffersTheTools(t *testing.T) {
	p, _ := newPlugin(t)
	m := p.Manifest()
	if m["name"] != "gesto" || !strings.Contains(m["description"].(string), "9.9.9") {
		t.Fatalf("manifest: %v", m)
	}
	var names []string
	for _, x := range m["tools"].([]any) {
		tool := x.(map[string]any)
		// preview is write: gosidian keeps the picture it gives back.
		if want := map[bool]string{true: "write", false: "read"}[tool["name"] == "preview"]; tool["access"] != want {
			t.Errorf("%v: access %v", tool["name"], tool["access"])
		}
		var schema map[string]any
		if err := json.Unmarshal(tool["input_schema"].(json.RawMessage), &schema); err != nil {
			t.Errorf("%v: schema: %v", tool["name"], err)
		}
		names = append(names, tool["name"].(string))
	}
	if strings.Join(names, ",") != "catalog,exercise,validate,render,preview" {
		t.Fatalf("tools: %v", names)
	}
	if _, err := json.Marshal(m); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogIsReadOnce(t *testing.T) {
	p, log := newPlugin(t)
	for range 3 {
		r, _ := p.handleCatalog(context.Background(), call(nil))
		if r.IsError || !strings.Contains(text(t, r), "hip_l") {
			t.Fatalf("catalog: %+v", r)
		}
		// The command's guide, then the plugin's line on the preview.
		var cat struct{ Guide []string }
		if err := json.Unmarshal([]byte(text(t, r)), &cat); err != nil || len(cat.Guide) != 2 || cat.Guide[0] != "write angles" || cat.Guide[1] != previewGuide {
			t.Fatalf("guide: %v %v", cat.Guide, err)
		}
	}
	calls, _ := os.ReadFile(log)
	if n := strings.Count(string(calls), "catalog"); n != 1 {
		t.Fatalf("gesto catalog ran %d times", n)
	}
}

func TestExerciseGivesALibraryNote(t *testing.T) {
	p, _ := newPlugin(t)
	r, _ := p.handleExercise(context.Background(), call(map[string]any{"name": "ponte"}))
	if r.IsError || !strings.Contains(text(t, r), "title: Ponte") {
		t.Fatalf("ponte: %+v", r)
	}
	r, _ = p.handleExercise(context.Background(), call(map[string]any{"name": "nessuno"}))
	if !r.IsError || !strings.Contains(text(t, r), "ponte") {
		t.Fatalf("unknown: %+v", r)
	}
	for _, bad := range []any{"../x", "Ponte", "", 3} {
		r, _ = p.handleExercise(context.Background(), call(map[string]any{"name": bad}))
		if !r.IsError {
			t.Fatalf("%v: accepted", bad)
		}
	}
}

func TestValidateGivesTheReportEvenWithErrors(t *testing.T) {
	p, _ := newPlugin(t)
	r, _ := p.handleValidate(context.Background(), call(map[string]any{"exercise": "poses: {}"}))
	if r.IsError || !strings.Contains(text(t, r), `"ok":true`) {
		t.Fatalf("good exercise: %+v", r)
	}
	r, _ = p.handleValidate(context.Background(), call(map[string]any{"exercise": "broken", "body": "female"}))
	if r.IsError || !strings.Contains(text(t, r), "poses.a.hip_l") {
		t.Fatalf("broken exercise: %+v", r)
	}
	r, _ = p.handleValidate(context.Background(), call(map[string]any{"exercise": "crash"}))
	if !r.IsError || !strings.Contains(text(t, r), "would not load") {
		t.Fatalf("crash: %+v", r)
	}
	r, _ = p.handleValidate(context.Background(), call(map[string]any{"exercise": "slow"}))
	if !r.IsError || !strings.Contains(text(t, r), "over 2s") {
		t.Fatalf("slow: %+v", r)
	}
}

func TestArgumentsAreChecked(t *testing.T) {
	p, log := newPlugin(t)
	for _, args := range []map[string]any{
		{},
		{"exercise": strings.Repeat("x", maxExercise+1)},
		{"exercise": "a", "body": "child"},
		{"exercise": "a", "build": "tall"},
		{"exercise": "a", "build": map[string]any{"age": 30.0}},
		{"exercise": "a", "build": map[string]any{"height": 3.0}},
		{"exercise": "a", "build": map[string]any{"weight": "80 --out x"}},
		{"exercise": "a", "build": map[string]any{"shape": "wide"}},
		{"exercise": "a", "build": map[string]any{"shape": map[string]any{"nose": 0.1}}},
		{"exercise": "a", "build": map[string]any{"shape": map[string]any{"waist": 1.5}}},
		{"exercise": "a", "build": map[string]any{"shape": map[string]any{"waist": "0.1 --out x"}}},
		{"exercise": "a", "views": []any{"under"}},
		{"exercise": "a", "views": []any{"side", "side", "side", "side", "side"}},
		{"exercise": "a", "at": []any{"top,bottom"}},
		{"exercise": "a", "at": "top"},
		{"exercise": "a", "palette": "pink"},
		{"exercise": "a", "palette": 3},
		{"exercise": "a", "theme": "sepia"},
		{"exercise": "a", "look": "bones"},
		{"exercise": "a", "pick": "Quadriceps"},
		{"exercise": "a", "pick": "quads --out x"},
	} {
		r, _ := p.handleRender(context.Background(), call(args))
		if !r.IsError {
			t.Errorf("%v: accepted", args)
		}
		r, _ = p.handlePreview(context.Background(), call(args))
		if !r.IsError {
			t.Errorf("preview %v: accepted", args)
		}
	}
	for _, name := range []any{"", "squat.png", "../squat", "-squat", "squat agente", strings.Repeat("a", 65), 3} {
		r, _ := p.handlePreview(context.Background(), call(map[string]any{"exercise": "a", "name": name}))
		if !r.IsError {
			t.Errorf("preview name %q: accepted", name)
		}
	}
	calls, _ := os.ReadFile(log)
	if strings.Contains(string(calls), "render") {
		t.Fatalf("gesto ran on a bad call: %s", calls)
	}
}

func TestRenderGivesThePictureAndTheSummary(t *testing.T) {
	p, log := newPlugin(t)
	r, _ := p.handleRender(context.Background(), call(map[string]any{
		"exercise": "poses: {}", "body": "male", "views": []any{"side", "front"}, "at": []any{"top", "1.5"},
		"build":   map[string]any{"muscle": 0.6, "height": 1.8, "weight": 82.0, "shape": map[string]any{"waist": 0.25, "neck": -0.1}},
		"palette": "blue", "theme": "light", "look": "muscles", "pick": "quadriceps_femoris",
	}))
	if r.IsError {
		t.Fatalf("render: %+v", r)
	}
	var img mcp.ImageContent
	for _, c := range r.Content {
		if ic, ok := c.(mcp.ImageContent); ok {
			img = ic
		}
	}
	if img.MIMEType != "image/png" || img.Data == "" {
		t.Fatalf("no picture: %+v", r.Content)
	}
	if s := text(t, r); strings.Contains(s, "files") || !strings.Contains(s, "columns") {
		t.Fatalf("summary: %s", s)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "--body male --build height=1.8,weight=82,muscle=0.6,neck=-0.1,waist=0.25 --views side,front --at top,1.5 --palette blue --theme light --view muscles --pick quadriceps_femoris") || !strings.Contains(string(calls), "--max-pixels 1000") {
		t.Fatalf("arguments: %s", calls)
	}
	r, _ = p.handleRender(context.Background(), call(map[string]any{"exercise": "broken"}))
	if !r.IsError || !strings.Contains(text(t, r), "phases[0]") {
		t.Fatalf("broken: %+v", r)
	}
}

func TestHandlerGuardsMCPAndServesTheViewer(t *testing.T) {
	p, _ := newPlugin(t)
	h, err := p.Handler()
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	noRedirect := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(path string, hdr map[string]string) *http.Response {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		for k, v := range hdr {
			req.Header.Set(k, v)
		}
		resp, err := noRedirect.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp
	}
	if r := get("/mcp", nil); r.StatusCode != http.StatusUnauthorized {
		t.Errorf("/mcp without a token: %d", r.StatusCode)
	}
	if r := get("/", nil); r.StatusCode != http.StatusFound || r.Header.Get("Location") != "/app/" {
		t.Errorf("/: %d %s", r.StatusCode, r.Header.Get("Location"))
	}
	r := get("/app/", nil)
	if r.StatusCode != http.StatusOK || !strings.Contains(r.Header.Get("Content-Security-Policy"), "'wasm-unsafe-eval'") ||
		!strings.Contains(r.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Errorf("/app/: %d %q", r.StatusCode, r.Header.Get("Content-Security-Policy"))
	}
	r = get("/pkg/full/gesto_web_bg.wasm", map[string]string{"Accept-Encoding": "gzip, br"})
	if r.Header.Get("Content-Encoding") != "br" || r.Header.Get("Content-Type") != "application/wasm" {
		t.Errorf("wasm: %q %q", r.Header.Get("Content-Encoding"), r.Header.Get("Content-Type"))
	}
	for _, path := range []string{"/assets/.secret", "/pkg/full/gesto_web_bg.wasm.br"} {
		if r := get(path, nil); r.StatusCode != http.StatusNotFound {
			t.Errorf("%s: %d", path, r.StatusCode)
		}
	}
	// The mux cleans a path that climbs: a redirect inside the package, never a file outside.
	if r := get("/../etc/passwd", nil); r.StatusCode == http.StatusOK {
		t.Errorf("/../etc/passwd: %d", r.StatusCode)
	}
	if r := get("/health", nil); r.StatusCode != http.StatusOK {
		t.Errorf("/health: %d", r.StatusCode)
	}
	// The references, as gosidian's window asks for them, and the crates' texts as text.
	if r := get("/app/about", nil); r.StatusCode != http.StatusOK || !strings.HasPrefix(r.Header.Get("Content-Type"), "text/html") {
		t.Errorf("/app/about: %d %q", r.StatusCode, r.Header.Get("Content-Type"))
	}
	if r := get("/licenses/crates/x-1.0/LICENSE-MIT", nil); r.StatusCode != http.StatusOK || r.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("a license: %d %q", r.StatusCode, r.Header.Get("Content-Type"))
	}
}

func TestTheAppIsOfferedWithTheAddress(t *testing.T) {
	p, _ := newPlugin(t)
	if _, ok := p.Manifest()["apps"]; ok {
		t.Fatal("an app without GESTO_PUBLIC_URL")
	}
	t.Setenv("GESTO_PUBLIC_URL", "https://gesto.example.com/")
	t.Setenv("GESTO_ALT_URLS", "http://127.0.0.1:8122, http://10.0.0.5:8122")
	t.Setenv("GESTO_FRAME_ANCESTORS", "https://vault.example.com http://127.0.0.1:8084")
	a, err := appConfig()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(a.ancestors, " ") != "https://vault.example.com http://127.0.0.1:8084" {
		t.Errorf("ancestors: %v", a.ancestors)
	}
	p.app = a
	m := p.Manifest()
	app := m["apps"].([]any)[0].(map[string]any)
	if app["url"] != "https://gesto.example.com/app/" || app["bridge"] != "block/1" || app["block"] != "gesto" || app["inline"] != true ||
		app["note_type"] != "gesto" || app["engine"] != "gesto 9.9.9" || app["title"] != "Gesto" {
		t.Errorf("app: %v", app)
	}
	if alt := app["alt_urls"].([]string); strings.Join(alt, " ") != "http://127.0.0.1:8122/app/ http://10.0.0.5:8122/app/" {
		t.Errorf("alt_urls: %v", alt)
	}
	if _, err := json.Marshal(m); err != nil {
		t.Fatal(err)
	}
}

func TestTheAppSettingsAreChecked(t *testing.T) {
	const pub, anc = "https://gesto.example.com", "https://vault.example.com"
	for _, env := range []map[string]string{
		{"GESTO_PUBLIC_URL": "gesto.example.com", "GESTO_FRAME_ANCESTORS": anc},
		{"GESTO_PUBLIC_URL": pub + "/?x=1", "GESTO_FRAME_ANCESTORS": anc},
		{"GESTO_PUBLIC_URL": pub},                       // nobody may frame it
		{"GESTO_ALT_URLS": "https://other.example.com"}, // the other address of which page?
		{"GESTO_PUBLIC_URL": pub, "GESTO_FRAME_ANCESTORS": anc + "/notes"},
		{"GESTO_PUBLIC_URL": pub, "GESTO_FRAME_ANCESTORS": anc + " 'self'"},
		{"GESTO_PUBLIC_URL": pub, "GESTO_FRAME_ANCESTORS": anc, "GESTO_ALT_URLS": "http://a:1,http://b:1,http://c:1,http://d:1,http://e:1"},
		{"GESTO_PUBLIC_URL": pub, "GESTO_FRAME_ANCESTORS": anc, "GESTO_APP_TITLE": strings.Repeat("x", 65)},
	} {
		for _, k := range []string{"GESTO_PUBLIC_URL", "GESTO_ALT_URLS", "GESTO_FRAME_ANCESTORS", "GESTO_APP_TITLE"} {
			t.Setenv(k, env[k])
		}
		if _, err := appConfig(); err == nil {
			t.Errorf("%v: no error", env)
		}
	}
}

// The preview is the note's picture: one row by default, given back as a
// file named after the note, which gosidian keeps among the attachments.
func TestPreviewGivesThePictureAsAFile(t *testing.T) {
	p, log := newPlugin(t)
	r, _ := p.handlePreview(context.Background(), call(map[string]any{"exercise": "poses: {}", "name": "squat-agente"}))
	if r.IsError {
		t.Fatalf("preview: %+v", r)
	}
	var blob mcp.BlobResourceContents
	for _, c := range r.Content {
		if er, ok := c.(mcp.EmbeddedResource); ok {
			blob, _ = er.Resource.(mcp.BlobResourceContents)
		}
	}
	if blob.URI != "file:///squat-agente.png" || blob.MIMEType != "image/png" || blob.Blob == "" {
		t.Fatalf("no file: %+v", r.Content)
	}
	var sum struct {
		Columns []any
		Line    string
		Put     string
	}
	if s := text(t, r); strings.Contains(s, "sheet.png") || json.Unmarshal([]byte(s), &sum) != nil || len(sum.Columns) != 1 {
		t.Fatalf("summary: %s", s)
	}
	// The line links the file by its name: gosidian rewrites it as the
	// attachment's address.
	if sum.Line != "![Gesto: squat-agente](squat-agente.png)" || !strings.Contains(sum.Put, "![Gesto:") {
		t.Fatalf("line %q, put %q", sum.Line, sum.Put)
	}
	calls, _ := os.ReadFile(log)
	if !strings.Contains(string(calls), "--views threequarter") {
		t.Fatalf("arguments: %s", calls)
	}
	r, _ = p.handlePreview(context.Background(), call(map[string]any{"exercise": "poses: {}", "views": []any{"side"}}))
	for _, c := range r.Content {
		if er, ok := c.(mcp.EmbeddedResource); ok {
			blob, _ = er.Resource.(mcp.BlobResourceContents)
		}
	}
	if r.IsError || blob.URI != "file:///gesto.png" {
		t.Fatalf("default name: %+v", r)
	}
	if calls, _ := os.ReadFile(log); !strings.Contains(string(calls), "--views side") {
		t.Fatalf("views: %s", calls)
	}
	r, _ = p.handlePreview(context.Background(), call(map[string]any{"exercise": "broken"}))
	if !r.IsError || !strings.Contains(text(t, r), "phases[0]") {
		t.Fatalf("broken: %+v", r)
	}
}
