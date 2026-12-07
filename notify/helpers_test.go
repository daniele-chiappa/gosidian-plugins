package main

// Shared pieces of the tests: the fakes of what the plugin talks to
// (internal/fake), a preset with their addresses, the plugin started on
// free ports with a clock the test moves, and its MCP client.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/daniele-chiappa/gosidian-plugins/notify/internal/fake"
	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

// testSecrets are the secrets of the tests: values a leak would show.
var testSecrets = Secrets{
	TelegramToken: "424242:AAH-sEcReT-bot-token-0123456789abcdef",
	NtfyToken:     "tk_sEcReTntfyToken0123456789abcd",
	SMTPUser:      "mailer",
	SMTPPassword:  "sEcReT-smtp-password-42",
}

func init() {
	for _, v := range []string{testSecrets.TelegramToken, testSecrets.NtfyToken, testSecrets.SMTPPassword} {
		remember(v)
	}
}

type fakes struct {
	tg   *fake.Telegram
	ntfy *fake.Ntfy
	smtp *fake.SMTP
	gs   *fake.Gosidian
}

func newFakes(t *testing.T) *fakes {
	t.Helper()
	tg, err := fake.NewTelegram(testSecrets.TelegramToken, nil)
	must(t, err)
	n, err := fake.NewNtfy(testSecrets.NtfyToken)
	must(t, err)
	s, err := fake.NewSMTP(testSecrets.SMTPUser, testSecrets.SMTPPassword)
	must(t, err)
	g, err := fake.NewGosidian(nil)
	must(t, err)
	f := &fakes{tg: tg, ntfy: n, smtp: s, gs: g}
	t.Cleanup(func() { tg.Close(); n.Close(); s.Close(); g.Close() })
	return f
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// presetText is a preset with every channel at the fakes: people alice
// (all three), bob (ntfy and email), carol (Telegram only), dave (email
// only); groups ops and all; rooms team (Telegram topics, auto_topics,
// ntfy) and alerts (ntfy only).
func presetText(t *testing.T, f *fakes, extra string) string {
	return fmt.Sprintf(`name: notify-test
store_dir: %s
gosidian_url: %s
time_zone: Europe/Rome
channels:
  telegram: {token_file: /run/secrets/tg, api_url: "%s", poll_timeout: 1}
  ntfy: {server: "%s", token_file: /run/secrets/ntfy}
  email: {host: 127.0.0.1, port: %d, security: none, user_file: /run/secrets/u, password_file: /run/secrets/p, from: "Notify <notify@example.com>"}
people:
  alice: {telegram: 1001, ntfy: alice-topic, email: alice@example.com}
  bob: {telegram: 1002, ntfy: bob-topic, email: bob@example.com}
  carol: {telegram: 1003}
  dave: {email: dave@example.com}
groups:
  ops: [alice, bob]
rooms:
  team:
    telegram: {chat: -1009, topics: {agents: 15, releases: 12}, auto_topics: true, max_auto_topics: 3}
    ntfy: team-topic
  alerts:
    ntfy: {topic: alerts-topic, topics: {errors: alerts-errors}}
%s`, t.TempDir(), f.gs.URL, f.tg.URL, f.ntfy.URL, f.smtp.Port, extra)
}

func noEnv(string) (string, bool) { return "", false }

func envOf(m map[string]string) envLookup {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

// parse is a preset of a text, or the test stops.
func parse(t *testing.T, text string) *Preset {
	t.Helper()
	p, err := parsePreset(text, "p", noEnv)
	must(t, err)
	return p
}

// presetOf is presetText parsed; extra adds keys at its top level.
func presetOf(t *testing.T, f *fakes, extra string) *Preset {
	t.Helper()
	return parse(t, presetText(t, f, extra))
}

type logBuf struct {
	mu    sync.Mutex
	lines []string
}

func (l *logBuf) add(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, s)
}

func (l *logBuf) all() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

func (l *logBuf) some(fn func(string) bool) bool {
	for _, s := range l.all() {
		if fn(s) {
			return true
		}
	}
	return false
}

func (l *logBuf) joined() string { return strings.Join(l.all(), "\n") }

type testApp struct {
	t       *testing.T
	app     *App
	preset  *Preset
	mcpURL  string
	pageURL string
	clock   *atomic.Int64
	logs    *logBuf
	mu      sync.Mutex
	cl      *client.Client
	stopped bool
}

type appOpts struct {
	now     int64
	secrets *Secrets
}

var defaultNow = time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC).UnixMilli()

func freePort(t *testing.T) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	defer ln.Close()
	return ln.Addr().(*net.TCPAddr).Port
}

// startApp starts the plugin on free ports, its public_url the reply
// page's, at a time the test sets (default 12:00 in Rome).
func startApp(t *testing.T, p *Preset, o appOpts) *testApp {
	t.Helper()
	clock := &atomic.Int64{}
	clock.Store(defaultNow)
	if o.now != 0 {
		clock.Store(o.now)
	}
	secrets := testSecrets
	if o.secrets != nil {
		secrets = *o.secrets
	}
	httpPort := freePort(t)
	if p.PublicURL == "" {
		p.PublicURL = fmt.Sprintf("http://127.0.0.1:%d", httpPort)
	}
	logs := &logBuf{}
	app, err := Start(StartOptions{Preset: p, Secrets: &secrets, Token: "t0k", Port: 0, HTTPPort: httpPort,
		Now: func() int64 { return clock.Load() }, TickEvery: -1,
		Log: func(m string, f *Obj) { logs.add(m + " " + jsJSON(f)) }})
	must(t, err)
	ta := &testApp{t: t, app: app, preset: p, clock: clock, logs: logs,
		mcpURL:  fmt.Sprintf("http://127.0.0.1:%d/mcp", app.MCPAddr.(*net.TCPAddr).Port),
		pageURL: fmt.Sprintf("http://127.0.0.1:%d", httpPort)}
	t.Cleanup(ta.stop)
	return ta
}

func (ta *testApp) now() int64      { return ta.clock.Load() }
func (ta *testApp) setNow(v int64)  { ta.clock.Store(v) }
func (ta *testApp) addNow(ms int64) { ta.clock.Add(ms) }
func (ta *testApp) tick()           { ta.app.Tick() }
func (ta *testApp) data() *Data     { return ta.app.Env.Store.Data }
func (ta *testApp) lock() func()    { ta.app.Env.mu.Lock(); return ta.app.Env.mu.Unlock }
func (ta *testApp) question(id string) *Question {
	defer ta.lock()()
	return ta.data().Questions[id]
}

// newClient connects an MCP client, as gosidian does.
func (ta *testApp) newClient() *client.Client {
	ta.t.Helper()
	c, err := client.NewStreamableHttpClient(ta.mcpURL, transport.WithHTTPHeaders(map[string]string{"Authorization": "Bearer t0k"}))
	must(ta.t, err)
	ctx := context.Background()
	must(ta.t, c.Start(ctx))
	_, err = c.Initialize(ctx, mcp.InitializeRequest{Params: mcp.InitializeParams{ProtocolVersion: mcp.LATEST_PROTOCOL_VERSION,
		ClientInfo: mcp.Implementation{Name: "gosidian-test", Version: "0"}, Capabilities: mcp.ClientCapabilities{}}})
	must(ta.t, err)
	return c
}

// call calls a node; project "": no _meta.
func (ta *testApp) call(name string, args map[string]any, project ...string) *mcp.CallToolResult {
	ta.t.Helper()
	ta.mu.Lock()
	if ta.cl == nil {
		ta.cl = ta.newClient()
	}
	c := ta.cl
	ta.mu.Unlock()
	pr, run := "demo", "r1"
	if len(project) > 0 {
		pr = project[0]
	}
	if len(project) > 1 {
		run = project[1]
	}
	req := mcp.CallToolRequest{}
	req.Params.Name = name
	req.Params.Arguments = args
	if pr != "" {
		req.Params.Meta = &mcp.Meta{AdditionalFields: map[string]any{"gosidian/project": pr, "gosidian/run": run}}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	r, err := c.CallTool(ctx, req)
	must(ta.t, err)
	return r
}

// stop stops the plugin, once.
func (ta *testApp) stop() {
	ta.mu.Lock()
	if ta.stopped {
		ta.mu.Unlock()
		return
	}
	ta.stopped = true
	if ta.cl != nil {
		_ = ta.cl.Close()
		ta.cl = nil
	}
	ta.mu.Unlock()
	ta.app.Close()
}

// key is the resume key of the tests.
var key = strings.Repeat("0123456789abcdef", 4)

func resumeURL(base string, run ...string) string {
	r := "r1"
	if len(run) > 0 {
		r = run[0]
	}
	return base + "/api/v1/runs/" + r + "/resume?key=" + key
}

// entry is an entry of sent[], as gosidian reads it.
type entry struct {
	To      string `json:"to"`
	Channel string `json:"channel"`
	Status  string `json:"status"`
	Error   string `json:"error,omitempty"`
	Image   string `json:"image,omitempty"`
	Note    string `json:"note,omitempty"`
}

type counts struct {
	Sent    int `json:"sent"`
	Held    int `json:"held"`
	Grouped int `json:"grouped"`
	Failed  int `json:"failed"`
}

// output is a node's structured output.
type output struct {
	ID        string   `json:"id"`
	OK        bool     `json:"ok"`
	Sent      []entry  `json:"sent"`
	Counts    counts   `json:"counts"`
	ExpiresAt string   `json:"expires_at"`
	Approvers []string `json:"approvers"`
	CanAnswer []string `json:"can_answer"`
	Canceled  bool     `json:"canceled"`
	Status    string   `json:"status"`
	raw       map[string]any
}

func textOfResult(r *mcp.CallToolResult) string {
	if len(r.Content) == 0 {
		return ""
	}
	if tc, ok := r.Content[0].(mcp.TextContent); ok {
		return tc.Text
	}
	return ""
}

func structured(t *testing.T, r *mcp.CallToolResult) *output {
	t.Helper()
	b, err := json.Marshal(r.StructuredContent)
	must(t, err)
	o := &output{}
	must(t, json.Unmarshal(b, o))
	must(t, json.Unmarshal(b, &o.raw))
	return o
}

// ok calls a node and gives its output, failing on an error.
func ok(t *testing.T, ta *testApp, name string, args map[string]any, project ...string) *output {
	t.Helper()
	r := ta.call(name, args, project...)
	if r.IsError {
		t.Fatalf("%s: %s", name, textOfResult(r))
	}
	return structured(t, r)
}

// refused calls a node and gives the error's text, failing when it worked.
func refused(t *testing.T, ta *testApp, name string, args map[string]any, project ...string) string {
	t.Helper()
	r := ta.call(name, args, project...)
	if !r.IsError {
		b, _ := json.Marshal(r.StructuredContent)
		t.Fatalf("%s worked: %s", name, b)
	}
	return textOfResult(r)
}

type rawResponse struct {
	status  int
	headers http.Header
	body    string
}

// raw sends a request to the reply page, its path as it is.
func raw(t *testing.T, base, path, method string, data *string, headers map[string]string) rawResponse {
	t.Helper()
	var body io.Reader
	if data != nil {
		body = strings.NewReader(*data)
	}
	req, err := http.NewRequest(method, base+"/", body)
	must(t, err)
	req.URL.Opaque = path
	if data != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
	must(t, err)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return rawResponse{status: res.StatusCode, headers: res.Header, body: string(b)}
}

func get(t *testing.T, base, path string) rawResponse { return raw(t, base, path, "GET", nil, nil) }

func post(t *testing.T, base, path, data string) rawResponse {
	return raw(t, base, path, "POST", &data, nil)
}

// at is a time of a day in Rome (UTC+2 on 2026-10-20, CEST).
func at(hhmm string, day ...string) int64 {
	d := "2026-10-20"
	if len(day) > 0 {
		d = day[0]
	}
	x, err := time.Parse(time.RFC3339, d+"T"+hhmm+":00+02:00")
	if err != nil {
		panic(err)
	}
	return x.UnixMilli()
}

// until waits for a condition, at most 5 seconds.
func until(t *testing.T, what string, fn func() bool) {
	t.Helper()
	end := time.Now().Add(5 * time.Second)
	for time.Now().Before(end) {
		if fn() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", what)
}

// --- assertions ---

func eq(t *testing.T, got, want any, msg ...any) {
	t.Helper()
	if !jsonEqual(got, want) {
		gb, _ := json.Marshal(got)
		wb, _ := json.Marshal(want)
		t.Fatalf("%s\n got: %s\nwant: %s", fmt.Sprint(msg...), gb, wb)
	}
}

// jsonEqual compares two values as JSON: what gosidian or a test of the
// plugin before it would see.
func jsonEqual(a, b any) bool {
	ab, err1 := json.Marshal(a)
	bb, err2 := json.Marshal(b)
	if err1 != nil || err2 != nil {
		return reflect.DeepEqual(a, b)
	}
	var x, y any
	_ = json.Unmarshal(ab, &x)
	_ = json.Unmarshal(bb, &y)
	return reflect.DeepEqual(x, y)
}

func match(t *testing.T, s, re string, msg ...any) {
	t.Helper()
	if !regexp.MustCompile(re).MatchString(s) {
		t.Fatalf("%s\n%q does not match %s", fmt.Sprint(msg...), s, re)
	}
}

func noMatch(t *testing.T, s, re string) {
	t.Helper()
	if regexp.MustCompile(re).MatchString(s) {
		t.Fatalf("%q matches %s", s, re)
	}
}

func check(t *testing.T, cond bool, msg ...any) {
	t.Helper()
	if !cond {
		t.Fatal(msg...)
	}
}

// J reads into a decoded JSON value: J(v, "a", 0, "b").
func J(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			a, _ := v.([]any)
			if k < 0 {
				k += len(a)
			}
			if k < 0 || k >= len(a) {
				return nil
			}
			v = a[k]
		}
	}
	return v
}

func S(v any, path ...any) string {
	s, _ := J(v, path...).(string)
	return s
}

func N(v any, path ...any) float64 {
	f, _ := J(v, path...).(float64)
	return f
}

func last[T any](list []T) T {
	var zero T
	if len(list) == 0 {
		return zero
	}
	return list[len(list)-1]
}

// --- the fakes' records, read ---

func ntfyBy(f *fakes, topic string) []map[string]any {
	var out []map[string]any
	for _, m := range f.ntfy.Messages() {
		if m["topic"] == topic {
			out = append(out, m)
		}
	}
	return out
}

func mailsTo(f *fakes, addr string) []fake.Mail {
	var out []fake.Mail
	for _, m := range f.smtp.Mails() {
		if len(m.To) > 0 && m.To[0] == "<"+addr+">" {
			out = append(out, m)
		}
	}
	return out
}

func bodies(calls []*fake.TgCall) []map[string]any {
	out := make([]map[string]any, len(calls))
	for i, c := range calls {
		out[i] = c.Body
	}
	return out
}

func tgTo(f *fakes, method string, chat float64) []*fake.TgCall {
	var out []*fake.TgCall
	for _, c := range f.tg.Of(method) {
		if N(c.Body, "chat_id") == chat {
			out = append(out, c)
		}
	}
	return out
}

var tokenInText = regexp.MustCompile(`/r/([A-Za-z0-9_-]{22})`)

func tokenOf(s string) string {
	m := tokenInText.FindStringSubmatch(s)
	if m == nil {
		return ""
	}
	return m[1]
}

// --- mails, read as a mail client does ---

// headersOf reads a mail's headers, unfolded, names in lower case.
func headersOf(m fake.Mail) map[string]string {
	head, _, _ := strings.Cut(m.Data, "\r\n\r\n")
	return parseHeaders(head)
}

func parseHeaders(head string) map[string]string {
	head = regexp.MustCompile(`\r\n[ \t]+`).ReplaceAllString(head, " ")
	out := map[string]string{}
	for _, l := range strings.Split(head, "\r\n") {
		if i := strings.IndexByte(l, ':'); i > 0 {
			out[strings.ToLower(l[:i])] = strings.TrimSpace(l[i+1:])
		}
	}
	return out
}

// words decodes a header's encoded words (RFC 2047), as a mail client
// does.
func words(h string) string {
	d := &mime.WordDecoder{}
	s, err := d.DecodeHeader(h)
	if err != nil {
		return h
	}
	return s
}

// part is a part of a mail: its headers (names in lower case) and its
// body, its transfer encoding undone.
type part struct {
	headers map[string]string
	data    []byte
}

func partOf(text string) part {
	head, raw, _ := strings.Cut(text, "\r\n\r\n")
	h := parseHeaders(head)
	enc := strings.ToLower(h["content-transfer-encoding"])
	var data []byte
	switch {
	case strings.Contains(enc, "base64"):
		data, _ = base64.StdEncoding.DecodeString(regexp.MustCompile(`\s+`).ReplaceAllString(raw, ""))
	case strings.Contains(enc, "quoted-printable"):
		data, _ = io.ReadAll(quotedprintable.NewReader(strings.NewReader(raw)))
	default:
		data = []byte(raw)
	}
	return part{headers: h, data: data}
}

// partsOf is a mail's parts: itself when it is not multipart.
func partsOf(m fake.Mail) []part {
	whole := partOf(m.Data)
	ct := whole.headers["content-type"]
	b := regexp.MustCompile(`(?i)boundary="?([^";]+)"?`).FindStringSubmatch(ct)
	if !regexp.MustCompile(`(?i)^multipart/`).MatchString(ct) || b == nil {
		return []part{whole}
	}
	_, body, _ := strings.Cut(m.Data, "\r\n\r\n")
	var out []part
	for i, x := range strings.Split(body, "--"+b[1]) {
		if i == 0 || strings.HasPrefix(x, "--") {
			continue
		}
		x = strings.TrimPrefix(x, "\r\n")
		x = strings.TrimSuffix(x, "\r\n")
		out = append(out, partOf(x))
	}
	return out
}

// textOf is a mail's text: its text/plain part, its encoding undone.
func textOf(m fake.Mail) string {
	parts := partsOf(m)
	t := parts[0]
	for _, p := range parts {
		ct := p.headers["content-type"]
		if ct == "" {
			ct = "text/plain"
		}
		if strings.HasPrefix(strings.ToLower(ct), "text/plain") {
			t = p
			break
		}
	}
	return strings.ReplaceAll(string(t.data), "\r\n", "\n")
}

func strp(s string) *string { return &s }
