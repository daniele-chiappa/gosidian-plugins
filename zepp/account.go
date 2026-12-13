package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The Zepp account the owner saves from gosidian's Settings (the
// plugin's tab): the App Token, the user ID and the region, in the plugin's
// volume, readable by the plugin alone. A value saved wins over the
// environment's; the sync after a save uses it, with no new container.
//
// The file keeps a list of accounts, one for now, so that a later version
// may hold several without moving the saved one.

const accountFileVersion = 1

// savedAccount is one account of the file.
type savedAccount struct {
	Name         string     `json:"name"`
	AppToken     string     `json:"app_token,omitempty"`
	TokenUpdated *time.Time `json:"token_updated,omitempty"`
	UserID       string     `json:"user_id,omitempty"`
	RegionHost   string     `json:"region_host,omitempty"`
}

type accountFile struct {
	Version  int            `json:"version"`
	Accounts []savedAccount `json:"accounts"`
}

// account is the account the library uses: the saved one's values over
// the environment's.
type account struct {
	AppToken   string
	UserID     string
	RegionHost string
	// Saved says which values come from the file.
	Saved savedAccount
}

func (l *Library) accountPath() string {
	return filepath.Join(l.set.DataDir, "gosidian-zepp-account.json")
}

// readSaved is the saved account; none, an empty one.
func (l *Library) readSaved() savedAccount {
	b, err := os.ReadFile(l.accountPath())
	if err != nil {
		return savedAccount{Name: "default"}
	}
	var f accountFile
	if json.Unmarshal(b, &f) != nil || f.Version != accountFileVersion || len(f.Accounts) == 0 {
		l.log.Warn("account: the saved account is unreadable; the environment's is used", "file", l.accountPath())
		return savedAccount{Name: "default"}
	}
	return f.Accounts[0]
}

func (l *Library) writeSaved(a savedAccount) error {
	b, err := json.Marshal(accountFile{Version: accountFileVersion, Accounts: []savedAccount{a}})
	if err != nil {
		return err
	}
	tmp := l.accountPath() + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, l.accountPath())
}

// current is the account the library uses now.
func (l *Library) current() account {
	s := l.readSaved()
	a := account{AppToken: l.set.AppToken, UserID: l.set.UserID, RegionHost: l.set.RegionHost, Saved: s}
	if s.AppToken != "" {
		a.AppToken = s.AppToken
	}
	if s.UserID != "" {
		a.UserID = s.UserID
	}
	if s.RegionHost != "" {
		a.RegionHost = s.RegionHost
	}
	return a
}

// regionChoices are the regions the settings offer: the hosts the
// manifest declares, as https origins. A region outside them would reach
// a host gosidian was not told of.
func (s Settings) regionChoices() []string {
	if s.RegionHost != "" {
		return []string{s.RegionHost}
	}
	return regionHosts
}

// settingsSchema is the form gosidian draws in its Settings.
func (s Settings) settingsSchema() map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{
		"app_token": map[string]any{"type": "string", "writeOnly": true, "title": "App Token",
			"description":  "The Zepp account's App Token, from watchface.zepp.com: only the sync gets it.",
			"descriptions": map[string]any{"it": "L'App Token dell'account Zepp, da watchface.zepp.com: lo riceve solo il sync."}},
		"user_id": map[string]any{"type": "string", "title": "User ID", "titles": map[string]any{"it": "ID utente"},
			"description":  "The account's user ID, which watchface.zepp.com gives with the token.",
			"descriptions": map[string]any{"it": "L'ID utente dell'account, che watchface.zepp.com dà col token."}},
		"region_host": map[string]any{"type": "string", "title": "Region", "titles": map[string]any{"it": "Regione"},
			"enum":         append([]string{""}, s.regionChoices()...),
			"description":  "Zepp's API host of the account; empty, the sync finds it.",
			"descriptions": map[string]any{"it": "L'host delle API di Zepp dell'account; vuoto, lo trova il sync."}},
	}}
}

// SettingsValues are the settings as gosidian's form reads them: the
// values in use, the token only as set or not.
func (l *Library) SettingsValues() map[string]any {
	a := l.current()
	secret := map[string]any{"set": a.AppToken != ""}
	if a.Saved.TokenUpdated != nil && a.Saved.AppToken != "" {
		secret["updated"] = a.Saved.TokenUpdated.Format(time.RFC3339)
	}
	return map[string]any{
		"values":  map[string]any{"user_id": a.UserID, "region_host": a.Saved.RegionHost},
		"secrets": map[string]any{"app_token": secret},
	}
}

// SaveSettings saves the fields the owner changed. A new user or region
// drops auth.json, which the next sync writes again for them.
func (l *Library) SaveSettings(values map[string]any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.readSaved()
	before := l.current()
	for name, v := range values {
		s, ok := v.(string)
		if !ok {
			return fmt.Errorf("%s: a string", name)
		}
		s = strings.TrimSpace(s)
		switch name {
		case "app_token":
			if s == "" || len(s) > 4096 || strings.ContainsAny(s, " \t\r\n") {
				return errors.New("app_token: the App Token as watchface.zepp.com gives it")
			}
			now := time.Now().UTC()
			a.AppToken, a.TokenUpdated = s, &now
		case "user_id":
			if len(s) > 64 || strings.ContainsAny(s, " \t\r\n") {
				return errors.New("user_id: the user ID as watchface.zepp.com gives it")
			}
			a.UserID = s
		case "region_host":
			if s != "" && !slices.Contains(l.set.regionChoices(), s) {
				return fmt.Errorf("region_host: one of %s, or empty", strings.Join(l.set.regionChoices(), ", "))
			}
			a.RegionHost = s
		default:
			return fmt.Errorf("%q is no setting of the plugin", name)
		}
	}
	if err := l.writeSaved(a); err != nil {
		return err
	}
	after := l.current()
	if after.UserID != before.UserID || after.RegionHost != before.RegionHost {
		if err := os.Remove(l.authPath()); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	l.log.Info("account: settings saved from gosidian", "fields", len(values))
	return nil
}

// TestAccount checks the account in use with Zepp: a probe of a day's
// summary at its region, which imports nothing.
func (l *Library) TestAccount(ctx context.Context) (bool, string) {
	if l.current().AppToken == "" {
		return false, "No App Token: save the account's, from watchface.zepp.com."
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, l.set.CallTimeout)
	defer cancel()
	if err := l.ensureAuth(ctx); err != nil {
		return false, err.Error()
	}
	report, code, err := l.run(ctx, "probe", "--streams", "daily_summary", "--days", "1", "--json")
	if err != nil {
		return false, err.Error()
	}
	auth, _ := l.readAuth()
	if c := probeError(report); code != exitOK || c != "" {
		if c == "" {
			c = fmt.Sprintf("exit %d", code)
		}
		return false, fmt.Sprintf("Zepp refused the account at %s (%s): check the App Token and the user ID", auth.RegionHost, c)
	}
	return true, "Zepp takes the account at " + auth.RegionHost + "."
}

// settingsTools are the internal tools of the account's settings.
var settingsTools = []struct {
	name, access, description string
	handler                   func(p *Plugin) server.ToolHandlerFunc
}{
	{"settings_get", "read", "The account's settings in use: the user ID, the region saved, whether an App Token is set (never the token).",
		func(p *Plugin) server.ToolHandlerFunc {
			return func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				return result(p.lib.SettingsValues())
			}
		}},
	{"settings_set", "write", "Saves the account's fields given in values: app_token, user_id, region_host.",
		func(p *Plugin) server.ToolHandlerFunc {
			return func(_ context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				values, ok := req.GetArguments()["values"].(map[string]any)
				if !ok || len(values) == 0 {
					return mcp.NewToolResultError("values: the fields to save"), nil
				}
				if err := p.lib.SaveSettings(values); err != nil {
					return mcp.NewToolResultError(err.Error()), nil
				}
				return result(map[string]any{"ok": true})
			}
		}},
	{"settings_test", "read", "Checks the account in use with Zepp, importing nothing.",
		func(p *Plugin) server.ToolHandlerFunc {
			return func(ctx context.Context, _ mcp.CallToolRequest) (*mcp.CallToolResult, error) {
				ok, msg := p.lib.TestAccount(ctx)
				return result(map[string]any{"ok": ok, "message": msg})
			}
		}},
}
