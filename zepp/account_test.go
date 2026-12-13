package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// The account the owner saves in gosidian's Settings (the plugin's tab):
// a form in the manifest, values saved in the volume and read by the next
// sync with no new container, the token never read back.
func TestAccountSettings(t *testing.T) {
	env := testEnv(t)
	env["ZEPPBRIDGE_APP_TOKEN"], env["ZEPP_USER_ID"] = "", ""
	p := testPlugin(t, env)
	c := startClient(t, p.Handler())

	// The manifest offers the form and its internal tools.
	man := p.Manifest()
	settings, _ := man["settings"].(map[string]any)
	if settings["get"] != "settings_get" || settings["set"] != "settings_set" || settings["test"] != "settings_test" {
		t.Fatalf("settings %v", settings)
	}
	props := settings["schema"].(map[string]any)["properties"].(map[string]any)
	if props["app_token"].(map[string]any)["writeOnly"] != true || len(props["region_host"].(map[string]any)["enum"].([]string)) != len(regionHosts)+1 {
		t.Errorf("schema %v", props)
	}
	internal := 0
	for _, tl := range man["tools"].([]any) {
		m := tl.(map[string]any)
		if strings.HasPrefix(m["name"].(string), "settings_") && m["internal"] == true {
			internal++
		}
	}
	if internal != 3 {
		t.Errorf("%d internal settings tools", internal)
	}

	// Nothing saved, no token: the sync says where to give it.
	got, msg := callTool(t, c, "settings_get", nil, "")
	if msg != "" || got["values"].(map[string]any)["user_id"] != "" || got["secrets"].(map[string]any)["app_token"].(map[string]any)["set"] != false {
		t.Fatalf("get before: %v %q", got, msg)
	}
	if _, msg := callTool(t, c, "sync", nil, "health"); !strings.Contains(msg, "gosidian's Settings") {
		t.Errorf("sync without a token: %q", msg)
	}

	// Saved, the token is set and never given back; the file is the
	// plugin's alone.
	if _, msg := callTool(t, c, "settings_set", map[string]any{"values": map[string]any{"app_token": "good", "user_id": "1234567"}}, ""); msg != "" {
		t.Fatal(msg)
	}
	got, _ = callTool(t, c, "settings_get", nil, "")
	b, _ := json.Marshal(got)
	if strings.Contains(string(b), "good") || got["values"].(map[string]any)["user_id"] != "1234567" ||
		got["secrets"].(map[string]any)["app_token"].(map[string]any)["set"] != true || got["secrets"].(map[string]any)["app_token"].(map[string]any)["updated"] == nil {
		t.Errorf("get after: %s", b)
	}
	if fi, err := os.Stat(p.lib.accountPath()); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("the account's file: %v %v", fi, err)
	}
	if st, _ := callTool(t, c, "sync_status", nil, "health"); st["token_set"] != true {
		t.Errorf("status: %v", st)
	}

	// The next sync uses them: it finds the region, as with the env.
	if rep, msg := callTool(t, c, "sync", nil, "health"); msg != "" || rep["status"] != "ok" {
		t.Fatalf("sync: %v %q", rep, msg)
	}
	if a, ok := p.lib.readAuth(); !ok || a.UserID != "1234567" || a.RegionHost != "https://api-mifit-de.zepp.com" {
		t.Errorf("auth.json %+v", a)
	}
	// The test of the account: a probe at its region.
	if res, msg := callTool(t, c, "settings_test", nil, ""); msg != "" || res["ok"] != true {
		t.Errorf("test: %v %q", res, msg)
	}

	// Another user drops auth.json, which the next sync writes for it.
	if _, msg := callTool(t, c, "settings_set", map[string]any{"values": map[string]any{"user_id": "7654321"}}, ""); msg != "" {
		t.Fatal(msg)
	}
	if _, ok := p.lib.readAuth(); ok {
		t.Error("auth.json of the other user kept")
	}
	// A token Zepp refuses: the test says so.
	if _, msg := callTool(t, c, "settings_set", map[string]any{"values": map[string]any{"app_token": "refused", "region_host": "https://api-mifit-de2.huami.com"}}, ""); msg != "" {
		t.Fatal(msg)
	}
	if res, _ := callTool(t, c, "settings_test", nil, ""); res["ok"] != false || !strings.Contains(res["message"].(string), "err.core.auth") {
		t.Errorf("test of a refused token: %v", res)
	}

	for name, values := range map[string]map[string]any{
		"a region the manifest does not declare": {"region_host": "https://evil.example.com"},
		"a token with a space":                   {"app_token": "a b"},
		"an empty token":                         {"app_token": " "},
		"a field it does not have":               {"password": "x"},
		"a number":                               {"user_id": 7},
	} {
		if _, msg := callTool(t, c, "settings_set", map[string]any{"values": values}, ""); msg == "" {
			t.Errorf("%s: saved", name)
		}
	}
}

// With ZEPP_REGION_HOST the form offers that region alone: the manifest
// declares no other host.
func TestAccountSettingsRegion(t *testing.T) {
	env := testEnv(t)
	env["ZEPP_REGION_HOST"] = "https://api-mifit-de2.huami.com"
	p := testPlugin(t, env)
	props := p.Manifest()["settings"].(map[string]any)["schema"].(map[string]any)["properties"].(map[string]any)
	if got := props["region_host"].(map[string]any)["enum"].([]string); strings.Join(got, " ") != " https://api-mifit-de2.huami.com" {
		t.Errorf("enum %q", got)
	}
}
