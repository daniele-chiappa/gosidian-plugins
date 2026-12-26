package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"sync"
	"time"
)

// The exit codes of zeppbridge-cli, a contract of ZeppBridge (docs/reference/
// cli-and-mcp.md): new ones may come, a meaning never changes.
const (
	exitOK          = 0
	exitFailed      = 1
	exitUsage       = 2
	exitNotSetUp    = 3 // no account, no token, or the token refused
	exitBusy        = 4 // another process writes the library
	exitCloud       = 5
	exitDatabase    = 6
	exitSchema      = 7
	exitIncomplete  = 8 // a stream failed; what was written stays
	statusOK        = "ok"
	statusPartial   = "partial"
	statusBusy      = "busy"
	authFileVersion = 1
)

// Library is ZeppBridge's library on disk, synced with zeppbridge-cli.
type Library struct {
	set Settings
	log *slog.Logger
	cli string

	// mu keeps one sync at a time: zeppbridge-cli would wait for its own
	// lock and give up with exit 4.
	mu sync.Mutex
}

// NewLibrary is the library of the plugin's settings.
func NewLibrary(set Settings, log *slog.Logger) *Library {
	return &Library{set: set, log: log, cli: filepath.Join(set.BinDir, "zeppbridge-cli")}
}

// Exists says whether a sync made the library.
func (l *Library) Exists() bool {
	_, err := os.Stat(filepath.Join(l.set.DataDir, "zepp.db"))
	return err == nil
}

// storedAuth is ZeppBridge's auth.json: the account and its region, no
// secret (the App Token comes from the environment).
type storedAuth struct {
	Version    int    `json:"version"`
	UserID     string `json:"user_id"`
	RegionHost string `json:"region_host"`
	UpdatedAt  string `json:"updated_at"`
}

func (l *Library) authPath() string { return filepath.Join(l.set.DataDir, "auth.json") }

func (l *Library) readAuth() (storedAuth, bool) {
	var a storedAuth
	b, err := os.ReadFile(l.authPath())
	if err != nil || json.Unmarshal(b, &a) != nil || a.UserID == "" || a.RegionHost == "" {
		return storedAuth{}, false
	}
	return a, true
}

func (l *Library) writeAuth(userID, host string) error {
	b, err := json.Marshal(storedAuth{Version: authFileVersion, UserID: userID, RegionHost: host,
		UpdatedAt: time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	tmp := l.authPath() + ".tmp"
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, l.authPath())
}

// cliEnv is the environment of zeppbridge-cli: the library, the App Token
// in use (ZeppBridge reads it from its environment, never from a file of
// its own), the time zone.
func (l *Library) cliEnv() []string {
	env := []string{"ZEPPBRIDGE_DATA_DIR=" + l.set.DataDir, "ZEPPBRIDGE_CREDENTIAL_STORE=env",
		"ZEPPBRIDGE_APP_TOKEN=" + l.current().AppToken, "HOME=" + os.TempDir(), "PATH=/usr/local/bin:/usr/bin:/bin"}
	if l.set.TZ != "" {
		env = append(env, "TZ="+l.set.TZ)
	}
	return env
}

// run runs zeppbridge-cli with args and gives its JSON on stdout and its
// exit code; stderr goes to the plugin's log as it is (the CLI never
// prints a token).
func (l *Library) run(ctx context.Context, args ...string) (map[string]any, int, error) {
	cmd := exec.CommandContext(ctx, l.cli, args...)
	cmd.Env = l.cliEnv()
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = os.Stderr
	cmd.WaitDelay = 5 * time.Second
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			return nil, -1, fmt.Errorf("zeppbridge-cli: %w", err)
		}
		code = ee.ExitCode()
		if ctx.Err() != nil {
			return nil, code, fmt.Errorf("zeppbridge-cli did not end in time: %w", ctx.Err())
		}
	}
	var report map[string]any
	if out.Len() > 0 && json.Unmarshal(out.Bytes(), &report) != nil {
		return nil, code, fmt.Errorf("zeppbridge-cli %s answered no JSON (exit %d)", args[0], code)
	}
	return report, code, nil
}

// ensureAuth writes auth.json when the settings name an account it does
// not hold: the region set, or the first of Zepp's regions that takes the
// App Token.
func (l *Library) ensureAuth(ctx context.Context) error {
	a := l.current()
	cur, ok := l.readAuth()
	if ok && (a.UserID == "" || a.UserID == cur.UserID) && (a.RegionHost == "" || a.RegionHost == cur.RegionHost) {
		return nil
	}
	if a.UserID == "" {
		return errors.New("the library has no account yet: save the user ID and the App Token in gosidian's Settings (the plugin's tab), or set ZEPP_USER_ID with ZEPPBRIDGE_APP_TOKEN")
	}
	if a.RegionHost != "" {
		return l.writeAuth(a.UserID, a.RegionHost)
	}
	host, err := l.findRegion(ctx, a.UserID)
	if err != nil {
		return err
	}
	l.log.Info("region", "host", host)
	return l.writeAuth(a.UserID, host)
}

// findRegion tries Zepp's regions with a probe of a day's summary, which
// imports nothing: the first that answers without an error holds the
// account. A network error ends the search, as it would end every probe.
func (l *Library) findRegion(ctx context.Context, userID string) (host string, err error) {
	// A probe reads its region in auth.json. A search that does not end
	// leaves none there: the next sync would take the last one tried for
	// the account's, and every one after it.
	defer func() {
		if err != nil {
			_ = os.Remove(l.authPath())
		}
	}()
	tried := map[string]string{}
	for _, host := range l.set.regionChoices() {
		if err := l.writeAuth(userID, host); err != nil {
			return "", err
		}
		report, code, err := l.run(ctx, "probe", "--streams", "daily_summary", "--days", "1", "--json")
		if err != nil {
			return "", err
		}
		errCode := probeError(report)
		if code == exitOK && errCode == "" {
			return host, nil
		}
		if errCode == "err.core.network" {
			return "", errors.New("Zepp could not be reached: check the container's network (it needs HTTPS to api-mifit*.zepp.com and *.huami.com)")
		}
		if errCode == "" {
			errCode = "exit " + strconv.Itoa(code)
		}
		tried[host] = errCode
	}
	return "", fmt.Errorf("no region of Zepp took the App Token (%v): get a new one at watchface.zepp.com, or set ZEPP_REGION_HOST", tried)
}

// probeError is the first error code of a probe's results.
func probeError(report map[string]any) string {
	results, _ := report["results"].([]any)
	for _, r := range results {
		if m, ok := r.(map[string]any); ok {
			if c, ok := m["errorCode"].(string); ok && c != "" {
				return c
			}
		}
	}
	if c, ok := report["errorKind"].(string); ok && c != "" {
		return c
	}
	return ""
}

// SyncOptions are a sync's settings: incremental (since the last one) or
// history (the days back, max chunks a run).
type SyncOptions struct {
	Mode      string
	Days      int
	MaxChunks int
}

// Sync pulls from Zepp what changed, or a stretch of history, into the
// library. Its result is ZeppBridge's report with a status: ok, partial
// (a stream failed, what was written stays) or busy (another sync held
// the library: not a failure, the next run catches up).
func (l *Library) Sync(ctx context.Context, o SyncOptions) (map[string]any, error) {
	if l.current().AppToken == "" {
		return nil, errors.New("no App Token: the sync needs the account's (watchface.zepp.com), saved in gosidian's Settings (the plugin's tab) or in ZEPPBRIDGE_APP_TOKEN")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, l.set.SyncTimeout)
	defer cancel()
	if err := l.ensureAuth(ctx); err != nil {
		return nil, err
	}
	args := []string{"sync", "--json"}
	switch o.Mode {
	case "", "incremental":
		args = append(args, "--mode", "incremental")
	case "history":
		days, chunks := o.Days, o.MaxChunks
		if days == 0 {
			days = 90
		}
		if chunks == 0 {
			chunks = 24
		}
		if days < 1 || days > 3650 || chunks < 1 || chunks > 720 {
			return nil, errors.New("history: days 1 to 3650, max_chunks 1 to 720")
		}
		args = append(args, "--mode", "history", "--days", strconv.Itoa(days))
		// Past a year ZeppBridge goes month by month, a few months a run;
		// under it, in one go, and it refuses --max-chunks.
		if days > 365 {
			args = append(args, "--max-chunks", strconv.Itoa(chunks))
		}
	default:
		return nil, fmt.Errorf("mode %q: incremental or history", o.Mode)
	}
	start := time.Now()
	report, code, err := l.run(ctx, args...)
	if err != nil {
		return nil, err
	}
	if report == nil {
		report = map[string]any{}
	}
	l.log.Info("sync", "mode", args[3], "exit", code, "records", report["recordsWritten"], "ms", time.Since(start).Milliseconds())
	switch code {
	case exitOK:
		report["status"] = statusOK
	case exitIncomplete:
		report["status"] = statusPartial
	case exitBusy:
		report["status"] = statusBusy
	case exitNotSetUp:
		return nil, errors.New("Zepp refused the App Token, or the library belongs to another account: get a new token at watchface.zepp.com and restart the plugin with it")
	case exitCloud:
		return nil, errors.New("Zepp did not answer: the sync will try again on its next run")
	case exitSchema:
		return nil, errors.New("the library was made by another version of ZeppBridge: the plugin's image and the library do not match")
	case exitDatabase:
		return nil, errors.New("the library's database could not be read or written: it needs a look")
	default:
		if msg, ok := report["message"].(string); ok && msg != "" {
			return nil, fmt.Errorf("zeppbridge-cli sync ended with exit %d: %s", code, msg)
		}
		return nil, fmt.Errorf("zeppbridge-cli sync ended with exit %d", code)
	}
	return report, nil
}

// Upgrade brings a library an older ZeppBridge wrote to the schema of the
// image's: a new ZeppBridge reads it only after zeppbridge-cli reprocess,
// which needs no network (3.4.0 over 3.2.1's: schema v53 to v60; 3.4.1
// over 3.4.0's: v60 to v63; each time 680 stored answers parsed again in
// 2 s). Until then every read answers
// schema_mismatch. It runs once at the start, and when a status finds the
// library behind; it says whether it upgraded.
func (l *Library) Upgrade(ctx context.Context) (bool, error) {
	if !l.Exists() {
		return false, nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	sctx, cancel := context.WithTimeout(ctx, l.set.CallTimeout)
	report, _, err := l.run(sctx, "status", "--json")
	cancel()
	if err != nil {
		return false, err
	}
	if report["errorKind"] != "schema_mismatch" {
		return false, nil
	}
	l.log.Info("the library is behind the image's ZeppBridge: upgrading it", "message", report["message"])
	rctx, cancel := context.WithTimeout(ctx, l.set.SyncTimeout)
	defer cancel()
	rep, code, err := l.run(rctx, "reprocess", "--json")
	if err != nil {
		return false, err
	}
	if code != exitOK || rep["ok"] != true {
		if msg, ok := rep["message"].(string); ok && msg != "" {
			return false, fmt.Errorf("zeppbridge-cli reprocess ended with exit %d: %s", code, msg)
		}
		return false, fmt.Errorf("zeppbridge-cli reprocess ended with exit %d", code)
	}
	l.log.Info("library upgraded", "from", rep["fromRevision"], "to", rep["toRevision"],
		"answers", rep["rawRecords"], "seconds", rep["elapsedSeconds"])
	return true, nil
}

// Status is ZeppBridge's state of the library, read without the network:
// when it was last synced, the streams, what is pending.
func (l *Library) Status(ctx context.Context) (map[string]any, error) {
	ctx, cancel := context.WithTimeout(ctx, l.set.CallTimeout)
	defer cancel()
	report, code, err := l.run(ctx, "status", "--json")
	if err != nil {
		return nil, err
	}
	if report["errorKind"] == "schema_mismatch" {
		// A library put back from a copy, or the start's upgrade not done:
		// upgrade it, then read again.
		if up, uerr := l.Upgrade(ctx); uerr != nil {
			l.log.Warn("upgrade", "err", uerr)
		} else if up {
			if report, code, err = l.run(ctx, "status", "--json"); err != nil {
				return nil, err
			}
		}
	}
	if report == nil {
		report = map[string]any{}
	}
	delete(report, "dataDir")
	if report["errorKind"] == "not_configured" {
		// ZeppBridge's text speaks of its desktop app, which the plugin
		// does without.
		report["message"] = "No library yet: the node zepp.sync makes it, with the account's App Token and user ID."
	}
	// A stream's fetch, parse and write are ZeppBridge's states, not its
	// records. 3.2.1 gave the last answer's, where an empty answer from
	// Zepp counted as a failed parse; 3.4.0 and later give parseErrorKind
	// and say ok after a sync whose report had the stream failed.
	report["notes"] = []any{"fetch, parse and write are ZeppBridge's states of each stream, not its records: the records the library holds stay when Zepp's answer is empty or cannot be read. A sync's own report, and get_data_health, say what each stream got and why."}
	report["library"] = code != exitNotSetUp
	report["token_set"] = l.current().AppToken != ""
	if a, ok := l.readAuth(); ok {
		report["region_host"] = a.RegionHost
	}
	return report, nil
}
