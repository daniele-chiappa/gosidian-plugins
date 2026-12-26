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
	"unicode"

	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

func testEnv(t *testing.T) map[string]string {
	t.Helper()
	return map[string]string{
		"GOSIDIAN_PLUGIN_TOKEN": "secret",
		"ZEPPBRIDGE_DATA_DIR":   t.TempDir(),
		"ZEPP_BIN_DIR":          testBin(t),
		"ZEPPBRIDGE_APP_TOKEN":  "good",
		"ZEPP_USER_ID":          "1234567",
		"TZ":                    "Europe/Rome",
	}
}

func load(t *testing.T, env map[string]string) Settings {
	t.Helper()
	s, err := LoadSettings(func(k string) string { return env[k] })
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func testPlugin(t *testing.T, env map[string]string) *Plugin {
	t.Helper()
	p := NewPlugin(load(t, env), slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(p.Close)
	if err := p.Init(context.Background()); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSettings(t *testing.T) {
	s := load(t, map[string]string{})
	if s.Name != "zepp" || s.DataDir != "/data" || s.BinDir != "/usr/local/bin" || s.SyncTimeout != 15*time.Minute ||
		s.CallTimeout != time.Minute || s.Routes || len(s.Projects) != 0 || s.PublicURL != "" {
		t.Errorf("defaults %+v", s)
	}
	s = load(t, map[string]string{"ZEPP_REGION_HOST": "HTTPS://API-MIFIT-DE2.HUAMI.COM/", "ZEPP_PROJECTS": " health, ,lab ",
		"ZEPP_ROUTES": "true", "ZEPP_SYNC_TIMEOUT": "60"})
	if s.RegionHost != "https://api-mifit-de2.huami.com" || strings.Join(s.Projects, "|") != "health|lab" || !s.Routes ||
		s.SyncTimeout != time.Minute {
		t.Errorf("settings %+v", s)
	}
	if !s.allowed("health") || s.allowed("other") || s.allowed("") {
		t.Error("ZEPP_PROJECTS")
	}
	if h := s.networkHosts(); len(h) != 1 || h[0] != "api-mifit-de2.huami.com" {
		t.Errorf("hosts %v", h)
	}
	for _, env := range []map[string]string{
		{"ZEPP_NAME": "Zepp"}, {"ZEPP_NAME": "memory"},
		{"ZEPPBRIDGE_DATA_DIR": "data"},
		{"ZEPP_REGION_HOST": "https://evil.example.com"}, {"ZEPP_REGION_HOST": "http://api-mifit-de2.huami.com"},
		{"ZEPP_REGION_HOST": "https://api-mifit-de2.huami.com:8443"}, {"ZEPP_REGION_HOST": "https://api-mifit.huami.com.evil.com"},
		{"ZEPP_ROUTES": "maybe"}, {"ZEPP_SYNC_TIMEOUT": "0"}, {"ZEPP_CALL_TIMEOUT": "x"},
		{"ZEPP_USER_ID": "12/34"},
		{"ZEPP_PUBLIC_URL": "https://zepp.example.com"}, // without frame ancestors
		{"ZEPP_ALT_URLS": "http://127.0.0.1:8090"},      // without a public address
		{"ZEPP_PUBLIC_URL": "https://zepp.example.com", "ZEPP_FRAME_ANCESTORS": "https://vault.example.com/path"},
	} {
		if _, err := LoadSettings(func(k string) string { return env[k] }); err == nil {
			t.Errorf("%v: no error", env)
		}
	}
	if len(load(t, map[string]string{}).networkHosts()) != len(regionHosts) {
		t.Error("without a region, every region's host")
	}
}

func hasCJK(s string) bool {
	for _, r := range s {
		if unicode.Is(unicode.Han, r) {
			return true
		}
	}
	return false
}

type manifest struct {
	Name     string `json:"name"`
	Version  string `json:"version"`
	Gosidian int    `json:"gosidian"`
	Nodes    []struct {
		Name, Tool string
	} `json:"nodes"`
	Tools []struct {
		Name        string         `json:"name"`
		Access      string         `json:"access"`
		Description string         `json:"description"`
		Input       map[string]any `json:"input_schema"`
		Internal    bool           `json:"internal"`
	} `json:"tools"`
	Permissions struct {
		Files   bool     `json:"files"`
		Network []string `json:"network"`
	} `json:"permissions"`
}

func readManifest(t *testing.T, p *Plugin) (manifest, string) {
	t.Helper()
	b, err := json.Marshal(p.Manifest())
	if err != nil {
		t.Fatal(err)
	}
	var m manifest
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m, string(b)
}

func TestManifest(t *testing.T) {
	p := testPlugin(t, testEnv(t))
	m, raw := readManifest(t, p)
	if m.Name != "zepp" || m.Gosidian != 1 || m.Permissions.Files || len(m.Permissions.Network) != len(regionHosts) {
		t.Errorf("manifest %s", raw)
	}
	if hasCJK(raw) {
		t.Errorf("the manifest has ZeppBridge's Chinese: %s", raw)
	}
	if !strings.Contains(raw, "ZeppBridge 3.4.1") {
		t.Error("the description names ZeppBridge's version")
	}
	// The agents' tools, then the internal ones of the account's settings,
	// which only gosidian calls.
	agents := m.Tools[:0:0]
	for _, tl := range m.Tools {
		if tl.Internal {
			if !strings.HasPrefix(tl.Name, "settings_") {
				t.Errorf("%s: internal", tl.Name)
			}
			continue
		}
		agents = append(agents, tl)
	}
	if len(agents) != len(readTools)+1 || agents[len(agents)-1].Name != "sync_status" || len(m.Tools) != len(agents)+3 {
		t.Fatalf("%d tools, %d the agents'", len(m.Tools), len(agents))
	}
	for _, tl := range agents {
		if tl.Access != "read" || tl.Input["type"] != "object" {
			t.Errorf("%s: %s %v", tl.Name, tl.Access, tl.Input)
		}
		if strings.HasPrefix(tl.Name, "sync_now") || tl.Name == "export_data" || strings.HasPrefix(tl.Name, "save_") ||
			strings.HasPrefix(tl.Name, "draft_") || strings.HasPrefix(tl.Name, "publish_") {
			t.Errorf("%s: a tool of ZeppBridge that writes or reaches the network", tl.Name)
		}
		if len("zepp_"+tl.Name) > 48 {
			t.Errorf("%s: longer than gosidian takes", tl.Name)
		}
	}
	// The schema is ZeppBridge's, its limits and lists kept.
	ctx := m.Tools[0]
	if ctx.Name != "get_training_context" || !strings.Contains(raw, `"maximum":90`) {
		t.Errorf("%+v", ctx)
	}
	if strings.Contains(raw, `"route"`) {
		t.Error("the section route is offered without ZEPP_ROUTES")
	}
	if len(m.Nodes) != 4 || m.Nodes[0].Name != "sync" || m.Nodes[1].Name != "day" || m.Nodes[2].Name != "periods" || m.Nodes[3].Name != "read" {
		t.Errorf("nodes %+v", m.Nodes)
	}

	env := testEnv(t)
	env["ZEPP_ROUTES"] = "true"
	_, raw = readManifest(t, testPlugin(t, env))
	if !strings.Contains(raw, `"route"`) || !strings.Contains(raw, "precise GPS track") {
		t.Error("with ZEPP_ROUTES the section route is offered")
	}
}

func TestBuildToolsMissing(t *testing.T) {
	if _, err := buildTools(json.RawMessage(`{"tools":[{"name":"get_training_context","inputSchema":{"type":"object"}}]}`), false); err == nil ||
		!strings.Contains(err.Error(), "get_athlete_profile") {
		t.Errorf("a ZeppBridge without the plugin's tools: %v", err)
	}
}

func callTool(t *testing.T, c *client.Client, name string, args map[string]any, project string) (map[string]any, string) {
	t.Helper()
	var req mcp.CallToolRequest
	req.Params.Name = name
	req.Params.Arguments = args
	if project != "" {
		req.Params.Meta = &mcp.Meta{AdditionalFields: map[string]any{"gosidian/project": project}}
	}
	res, err := c.CallTool(context.Background(), req)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	if res.IsError {
		var texts []string
		for _, c := range res.Content {
			if tc, ok := c.(mcp.TextContent); ok {
				texts = append(texts, tc.Text)
			}
		}
		return nil, strings.Join(texts, " ")
	}
	b, _ := json.Marshal(res.StructuredContent)
	var out map[string]any
	_ = json.Unmarshal(b, &out)
	return out, ""
}

func startClient(t *testing.T, h http.Handler) *client.Client {
	t.Helper()
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)
	for _, auth := range []string{"", "Bearer wrong"} {
		req, _ := http.NewRequest("POST", ts.URL+"/mcp", strings.NewReader("{}"))
		if auth != "" {
			req.Header.Set("Authorization", auth)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusUnauthorized {
			t.Errorf("token %q: %d", auth, resp.StatusCode)
		}
	}
	c, err := client.NewStreamableHttpClient(ts.URL+"/mcp", transport.WithHTTPHeaders(map[string]string{"Authorization": "Bearer secret"}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	ctx := context.Background()
	if err := c.Start(ctx); err != nil {
		t.Fatal(err)
	}
	var init mcp.InitializeRequest
	init.Params.ProtocolVersion = mcp.LATEST_PROTOCOL_VERSION
	init.Params.ClientInfo = mcp.Implementation{Name: "test", Version: "0"}
	if _, err := c.Initialize(ctx, init); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestSyncAndRead(t *testing.T) {
	env := testEnv(t)
	env["ZEPP_PROJECTS"] = "health"
	env["ZEPP_CALL_TIMEOUT"] = "2"
	p := testPlugin(t, env)
	c := startClient(t, p.Handler())

	// No library before the first sync.
	if _, msg := callTool(t, c, "get_training_context", nil, "health"); !strings.Contains(msg, "no sync has run yet") {
		t.Errorf("before a sync: %q", msg)
	}
	st, msg := callTool(t, c, "sync_status", nil, "health")
	stNotes, _ := json.Marshal(st["notes"])
	if msg != "" || st["library"] != false || st["token_set"] != true || st["dataDir"] != nil ||
		!strings.Contains(st["message"].(string), "zepp.sync makes it") || !strings.Contains(string(stNotes), "the records the library holds stay") {
		t.Errorf("status %v %q", st, msg)
	}
	// Another project is refused, and a call with none.
	for _, project := range []string{"other", ""} {
		if _, msg := callTool(t, c, "sync", nil, project); !strings.Contains(msg, "ZEPP_PROJECTS") {
			t.Errorf("project %q: %q", project, msg)
		}
	}

	// The first sync finds the region: the fake takes the token at
	// api-mifit-de.zepp.com, the third tried.
	rep, msg := callTool(t, c, "sync", map[string]any{}, "health")
	if msg != "" || rep["status"] != "ok" || rep["recordsWritten"] != float64(5) || rep["mode"] != "incremental" {
		t.Fatalf("sync %v %q", rep, msg)
	}
	// The streams' messages in English: an empty answer said as such.
	if b, _ := json.Marshal(rep["streams"]); hasCJK(string(b)) || !strings.Contains(string(b), "nothing new since the last sync") ||
		!strings.Contains(string(b), "1 optional answers had no record") {
		t.Errorf("the streams' messages: %s", b)
	}
	auth, ok := p.lib.readAuth()
	if !ok || auth.UserID != "1234567" || auth.RegionHost != "https://api-mifit-de.zepp.com" || auth.Version != 1 {
		t.Errorf("auth.json %+v", auth)
	}
	if fi, err := os.Stat(p.lib.authPath()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("auth.json mode %v %v", fi.Mode(), err)
	}
	calls, _ := os.ReadFile(filepath.Join(env["ZEPPBRIDGE_DATA_DIR"], "calls.log"))
	if n := strings.Count(string(calls), "probe "); n != 3 {
		t.Errorf("%d probes:\n%s", n, calls)
	}
	// A second sync keeps the region.
	if _, msg := callTool(t, c, "sync", map[string]any{"mode": "history", "days": 30}, "health"); msg != "" {
		t.Fatal(msg)
	}
	calls, _ = os.ReadFile(filepath.Join(env["ZEPPBRIDGE_DATA_DIR"], "calls.log"))
	if strings.Count(string(calls), "probe ") != 3 || !strings.Contains(string(calls), "sync --json --mode history --days 30 @https://api-mifit-de.zepp.com") {
		t.Errorf("calls:\n%s", calls)
	}
	// Past a year, a few months a run.
	if _, msg := callTool(t, c, "sync", map[string]any{"mode": "history", "days": 730, "max_chunks": 6}, "health"); msg != "" {
		t.Fatal(msg)
	}
	calls, _ = os.ReadFile(filepath.Join(env["ZEPPBRIDGE_DATA_DIR"], "calls.log"))
	if !strings.Contains(string(calls), "sync --json --mode history --days 730 --max-chunks 6 @") {
		t.Errorf("calls:\n%s", calls)
	}
	if _, msg := callTool(t, c, "sync", map[string]any{"mode": "history", "days": 9000}, "health"); !strings.Contains(msg, "3650") {
		t.Errorf("history of 9000 days: %q", msg)
	}
	if _, msg := callTool(t, c, "sync", map[string]any{"mode": "all"}, "health"); !strings.Contains(msg, "incremental or history") {
		t.Errorf("mode all: %q", msg)
	}

	// The reads: ZeppBridge's structured content, without its scope, its
	// fixed texts in English.
	out, msg := callTool(t, c, "get_training_context", map[string]any{"days": 7}, "health")
	notes, _ := json.Marshal(out["notes"])
	if msg != "" || out["window"] != float64(7) || out["scope"] != nil || hasCJK(out["missingValues"].(string)) || hasCJK(out["time"].(string)) ||
		hasCJK(string(notes)) || !strings.Contains(string(notes), "planUncertain") {
		t.Errorf("context %v %q", out, msg)
	}
	out, msg = callTool(t, c, "list_workouts", nil, "health")
	if msg != "" || out["workouts"] == nil || out["scope"] != nil {
		t.Errorf("workouts from text %v %q", out, msg)
	}
	if _, msg := callTool(t, c, "get_workout_detail", map[string]any{"workoutId": "boom"}, "health"); !strings.Contains(msg, "err.mcp.not_found") {
		t.Errorf("a tool error: %q", msg)
	}
	if _, msg := callTool(t, c, "get_workout_series", map[string]any{"workoutId": "1", "section": "route"}, "health"); !strings.Contains(msg, "ZEPP_ROUTES") {
		t.Errorf("the route: %q", msg)
	}
	// The node read calls the same reads, and no other tool of ZeppBridge.
	out, msg = callTool(t, c, "read", map[string]any{"tool": "get_training_context", "arguments": map[string]any{"days": 3}}, "health")
	if msg != "" || out["window"] != float64(3) {
		t.Errorf("read node %v %q", out, msg)
	}
	if _, msg := callTool(t, c, "read", map[string]any{"tool": "sync_now"}, "health"); !strings.Contains(msg, "none of the plugin's reads") {
		t.Errorf("read sync_now: %q", msg)
	}

	// A child that hangs is killed at the deadline, one that dies is
	// started again: the next read works.
	if _, msg := callTool(t, c, "get_workout_detail", map[string]any{"workoutId": "hang"}, "health"); !strings.Contains(msg, "in time") {
		t.Errorf("hang: %q", msg)
	}
	if _, msg := callTool(t, c, "get_workout_detail", map[string]any{"workoutId": "die"}, "health"); msg == "" {
		t.Error("die: no error")
	}
	if _, msg := callTool(t, c, "get_training_context", nil, "health"); msg != "" {
		t.Errorf("after the child died: %q", msg)
	}
	st, _ = callTool(t, c, "sync_status", nil, "health")
	if st["library"] != true || st["region_host"] != "https://api-mifit-de.zepp.com" {
		t.Errorf("status after a sync %v", st)
	}
}

func TestSyncOutcomes(t *testing.T) {
	for token, want := range map[string]string{"busy": "busy", "partial": "partial", "refused": "refused the App Token",
		"net": "could not be reached", "": "no App Token"} {
		env := testEnv(t)
		env["ZEPPBRIDGE_APP_TOKEN"] = token
		if token == "busy" || token == "partial" || token == "refused" {
			env["ZEPP_REGION_HOST"] = "https://api-mifit-de2.huami.com"
		}
		p := testPlugin(t, env)
		rep, err := p.lib.Sync(context.Background(), SyncOptions{})
		got := ""
		if err != nil {
			got = err.Error()
		} else {
			got, _ = rep["status"].(string)
		}
		if !strings.Contains(got, want) {
			t.Errorf("token %q: %q, want %q", token, got, want)
		}
		if token == "net" {
			if _, ok := p.lib.readAuth(); ok {
				t.Error("a region search that failed leaves no auth.json")
			}
		}
	}

	// A token no region takes.
	env := testEnv(t)
	env["ZEPP_BIN_DIR"] = testBin(t)
	p := testPlugin(t, env)
	regionHostsSaved := regionHosts
	regionHosts = []string{"https://api-mifit-de2.huami.com", "https://api-mifit-us.huami.com"}
	t.Cleanup(func() { regionHosts = regionHostsSaved })
	if _, err := p.lib.Sync(context.Background(), SyncOptions{}); err == nil || !strings.Contains(err.Error(), "no region") ||
		!strings.Contains(err.Error(), "err.core.auth") {
		t.Errorf("no region: %v", err)
	}

	// Without a user ID there is nothing to write auth.json with.
	env = testEnv(t)
	delete(env, "ZEPP_USER_ID")
	p = testPlugin(t, env)
	if _, err := p.lib.Sync(context.Background(), SyncOptions{}); err == nil || !strings.Contains(err.Error(), "ZEPP_USER_ID") {
		t.Errorf("no user: %v", err)
	}
}

func TestHealth(t *testing.T) {
	p := testPlugin(t, testEnv(t))
	w := httptest.NewRecorder()
	p.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/health", nil))
	var h map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &h); err != nil || h["status"] != "ok" || h["zeppbridge"] != "3.4.1" || h["library"] != false {
		t.Errorf("health %d %s", w.Code, w.Body)
	}
	if w.Header().Get("X-Frame-Options") != "DENY" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers %v", w.Header())
	}
}

// A library an older ZeppBridge wrote is upgraded with reprocess, once: by
// the start's Upgrade, and by a status that finds it behind.
func TestLibraryUpgrade(t *testing.T) {
	env := testEnv(t)
	p := testPlugin(t, env)
	dir := env["ZEPPBRIDGE_DATA_DIR"]
	calls := func() string {
		b, _ := os.ReadFile(filepath.Join(dir, "calls.log"))
		return string(b)
	}
	// No library: nothing to upgrade.
	if up, err := p.lib.Upgrade(context.Background()); up || err != nil {
		t.Fatalf("no library: %v %v", up, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "zepp.db"), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "old-schema"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if up, err := p.lib.Upgrade(context.Background()); !up || err != nil {
		t.Fatalf("old schema: %v %v", up, err)
	}
	if up, err := p.lib.Upgrade(context.Background()); up || err != nil {
		t.Fatalf("upgraded already: %v %v", up, err)
	}
	if n := strings.Count(calls(), "reprocess --json"); n != 1 {
		t.Errorf("reprocess ran %d times:\n%s", n, calls())
	}
	// A library put back from a copy: the status upgrades it and reads again.
	if err := os.WriteFile(filepath.Join(dir, "old-schema"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := p.lib.Status(context.Background())
	if err != nil || st["ok"] != true || st["errorKind"] != nil {
		t.Errorf("status after the upgrade: %v %v", st, err)
	}
	if n := strings.Count(calls(), "reprocess --json"); n != 2 {
		t.Errorf("reprocess ran %d times:\n%s", n, calls())
	}
}

// A first sync stopped while it looks for the account's region leaves no
// region behind: the next one looks again, and finds it.
func TestRegionSearchStopped(t *testing.T) {
	p := testPlugin(t, testEnv(t))
	slow := filepath.Join(p.set.DataDir, "slow")
	if err := os.WriteFile(slow, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	if _, err := p.lib.Sync(ctx, SyncOptions{}); err == nil {
		t.Fatal("a sync stopped at its first probe says it went")
	}
	if a, ok := p.lib.readAuth(); ok {
		t.Errorf("a region no probe confirmed is kept: %s", a.RegionHost)
	}
	if err := os.Remove(slow); err != nil {
		t.Fatal(err)
	}
	if _, err := p.lib.Sync(context.Background(), SyncOptions{}); err != nil {
		t.Fatal(err)
	}
	if a, _ := p.lib.readAuth(); a.RegionHost != "https://api-mifit-de.zepp.com" {
		t.Errorf("region %q", a.RegionHost)
	}
}
