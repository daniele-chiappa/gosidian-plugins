package main

// gosidian-notify's servers: MCP at /mcp (Streamable HTTP, stateless, the
// bearer of gosidian) and GET /health on PORT (8000); the reply page at
// /r/<token> and /health on NOTIFY_HTTP_PORT (8080), for the people's
// browsers. A ticker sends the digests of the quiet hours and the counts of
// the grouped keys, expires the questions, tries again the answers gosidian
// has not taken yet and removes the images no held question needs.

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"runtime/debug"
	"sync"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// version is set at build time (-ldflags "-X main.version=…"); the
// environment's PLUGIN_VERSION, when set, says it instead.
var version = "dev"

const (
	// maxRequest bounds a call's body: a node's settings are text (65536
	// characters at most of a text), its image a reference, never bytes.
	maxRequest = 1 << 20
	tickEvery  = 15 * time.Second
)

func describe(name string, p *Preset) string {
	switch name {
	case "send":
		return "Notifies people, groups and rooms of the preset on their channels (" + joinComma(configured(p)) + "): plain text, cut to each channel's length, and an image of the project if given. In quiet hours low and normal wait for one digest; the same key within " + formatDuration(p.Limits.GroupWindow) + " is counted, not sent again"
	case "ask":
		return "Asks a choice of 2 to 4 (the first the positive one), with an image of the project if given, and POSTs the first valid answer to the run's resume_url, for a wait.call: Telegram's buttons, or a link to the plugin's reply page on ntfy and email. Only the people of to, or the approvers, answer; it waits " + formatDuration(p.Limits.Expires) + " by default"
	}
	return "Withdraws an open question of the project (decided elsewhere): its links stop working, its buttons say so"
}

func joinComma(list []string) string {
	out := ""
	for i, s := range list {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}

var nodeNames = []string{"send", "ask", "cancel"}

// manifest is what the plugin says of itself to gosidian.
func manifest(p *Preset) *Obj {
	inputs, outputs := inputSchemas(p), outputSchemas()
	nodes := make([]any, 0, 3)
	for _, n := range nodeNames {
		node := NewObj("name", n, "tool", n, "description", describe(n, p))
		if n != "cancel" {
			// The image: gosidian hands a reference, which the plugin
			// fetches from gosidian (gosidian_api, in the network below).
			node.Set("files", []any{"image"})
			node.Set("file_refs", true)
		}
		in, _ := inputs.Get(n)
		out, _ := outputs.Get(n)
		node.Set("input_schema", in)
		node.Set("output_schema", out)
		nodes = append(nodes, node)
	}
	return NewObj("name", p.Name, "version", version, "gosidian", 1, "description", p.Description, "nodes", nodes,
		"permissions", NewObj("files", true, "network", hostsOfPreset(p)))
}

// StartOptions start the plugin.
type StartOptions struct {
	Preset  *Preset
	Secrets *Secrets
	Token   string
	// Port and HTTPPort: 0, a free one, which App's MCPAddr and HTTPAddr
	// say (the tests).
	Port     int
	HTTPPort int
	Now      func() int64
	// TickEvery: 0, every 15 seconds; less than 0, no ticker (the tests
	// tick by hand).
	TickEvery time.Duration
	// Log takes the log's lines, every secret taken out; nil: stderr.
	Log func(msg string, fields *Obj)
}

// App is a running plugin.
type App struct {
	Env      *Env
	MCPAddr  net.Addr
	HTTPAddr net.Addr

	mcpSrv  *http.Server
	pageSrv *http.Server
	schemas *Obj
	man     *Obj

	tickMu  sync.Mutex
	ticking chan struct{}
	stopTk  chan struct{}
	tkDone  chan struct{}
}

var logMu sync.Mutex

// stderrLog writes a line of JSON on stderr.
func stderrLog(msg string, fields *Obj) {
	line := NewObj("time", time.Now().UTC().Format("2006-01-02T15:04:05.000Z"), "msg", msg)
	for _, k := range fields.Keys() {
		v, _ := fields.Get(k)
		line.Set(k, v)
	}
	logMu.Lock()
	defer logMu.Unlock()
	fmt.Fprintln(os.Stderr, jsJSON(line))
}

func kvObj(kv []any) *Obj {
	o := NewObj()
	for i := 0; i+1 < len(kv); i += 2 {
		k, _ := kv[i].(string)
		o.Set(k, kv[i+1])
	}
	return o
}

// Start starts the plugin.
func Start(o StartOptions) (*App, error) {
	p := o.Preset
	raw := o.Log
	if raw == nil {
		raw = stderrLog
	}
	logf := func(msg string, kv ...any) { raw(redact(msg), redactAll(kvObj(kv)).(*Obj)) }
	var secrets Secrets
	if o.Secrets != nil {
		secrets = *o.Secrets
	} else {
		s, err := loadSecrets(p)
		if err != nil {
			return nil, err
		}
		secrets = s
	}
	now := o.Now
	if now == nil {
		now = func() int64 { return time.Now().UnixMilli() }
	}
	store := NewStore(p.StoreDir, logf)
	if err := store.Open(time.Now().UnixMilli()); err != nil {
		return nil, err
	}
	env := &Env{Preset: p, Store: store, Channels: map[string]Channel{}, logf: logf, Now: now, HTTP: noRedirects(), sending: map[*Resume]bool{}}
	if p.Channels.Telegram != nil {
		env.Telegram = NewTelegram(env, secrets.TelegramToken)
		env.Channels["telegram"] = env.Telegram
	}
	if p.Channels.Ntfy != nil {
		env.Channels["ntfy"] = NewNtfy(env, secrets.NtfyToken)
	}
	if p.Channels.Email != nil {
		env.Channels["email"] = NewEmail(env, secrets.SMTPUser, secrets.SMTPPassword)
	}
	a := &App{Env: env, schemas: toolSchemas(p), man: manifest(p), stopTk: make(chan struct{}), tkDone: make(chan struct{})}

	mcpLn, err := net.Listen("tcp", fmt.Sprintf(":%d", o.Port))
	if err != nil {
		return nil, err
	}
	a.MCPAddr = mcpLn.Addr()
	a.mcpSrv = &http.Server{Handler: a.mcpHandler(o.Token), ReadHeaderTimeout: time.Minute, ReadTimeout: 5 * time.Minute}
	go func() { _ = a.mcpSrv.Serve(mcpLn) }()
	pageLn, err := net.Listen("tcp", fmt.Sprintf(":%d", o.HTTPPort))
	if err != nil {
		_ = a.mcpSrv.Close()
		return nil, err
	}
	a.HTTPAddr = pageLn.Addr()
	a.pageSrv = &http.Server{Handler: env.pageHandler(), ReadHeaderTimeout: 20 * time.Second, ReadTimeout: 30 * time.Second}
	go func() { _ = a.pageSrv.Serve(pageLn) }()

	// The first tick (what was held while the plugin was down) does not
	// hold up the start.
	go a.Tick()
	every := o.TickEvery
	if every == 0 {
		every = tickEvery
	}
	if every > 0 {
		go func() {
			defer close(a.tkDone)
			t := time.NewTicker(every)
			defer t.Stop()
			for {
				select {
				case <-a.stopTk:
					return
				case <-t.C:
					go a.Tick()
				}
			}
		}()
	} else {
		close(a.tkDone)
	}
	if env.Telegram != nil {
		env.Telegram.Start()
	}
	return a, nil
}

// Tick does at once what the ticker does; a tick that runs already is
// waited for.
func (a *App) Tick() {
	a.tickMu.Lock()
	if a.ticking != nil {
		ch := a.ticking
		a.tickMu.Unlock()
		<-ch
		return
	}
	ch := make(chan struct{})
	a.ticking = ch
	a.tickMu.Unlock()
	defer func() {
		a.tickMu.Lock()
		a.ticking = nil
		a.tickMu.Unlock()
		close(ch)
	}()
	e := a.Env
	steps := []struct {
		what string
		fn   func()
	}{
		{"release", func() {
			e.release(context.Background(), func(q *Question, d Dest) Outgoing { return e.questionOutgoing(q, d, nil, nil) })
		}},
		{"groups", func() { e.closeGroups(context.Background()) }},
		{"questions", e.sweep},
		{"images", e.Store.SweepImages},
	}
	for _, s := range steps {
		func() {
			defer func() {
				if r := recover(); r != nil {
					e.Log("tick: "+s.what+" failed", "error", fmt.Sprint(r))
				}
			}()
			e.mu.Lock()
			defer e.mu.Unlock()
			s.fn()
		}()
	}
}

// Close stops the plugin: the ticker, Telegram's updates, the work left in
// the background, the servers.
func (a *App) Close() {
	close(a.stopTk)
	<-a.tkDone
	a.tickMu.Lock()
	ch := a.ticking
	a.tickMu.Unlock()
	if ch != nil {
		<-ch
	}
	if a.Env.Telegram != nil {
		a.Env.Telegram.Close()
	}
	a.Env.bg.Wait()
	_ = a.mcpSrv.Close()
	_ = a.pageSrv.Close()
}

// health is GET /health of the MCP port.
func (a *App) health() string {
	e := a.Env
	e.mu.Lock()
	open := 0
	for _, q := range e.Store.Data.Questions {
		if q.Status == "open" {
			open++
		}
	}
	held := len(e.Store.Data.Held)
	e.mu.Unlock()
	return jsJSON(NewObj("status", "ok", "plugin", "notify", "name", e.Preset.Name, "version", version,
		"channels", configured(e.Preset), "open_questions", open, "held", held))
}

type nodeFunc func(ctx context.Context, schemas *Obj, args any, meta map[string]any) (*Result, error)

func (a *App) node(name string) nodeFunc {
	switch name {
	case "send":
		return a.Env.send
	case "ask":
		return a.Env.ask
	}
	return a.Env.cancel
}

// call runs a node for MCP: its output redacted, or its error.
func (a *App) call(name string) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (res *mcp.CallToolResult, _ error) {
		meta := map[string]any{}
		if req.Params.Meta != nil {
			for k, v := range req.Params.Meta.AdditionalFields {
				meta[k] = fromGo(v)
			}
		}
		var args any
		if len(req.Params.RawArguments) > 0 {
			if v, err := parseJSON(req.Params.RawArguments); err == nil {
				args = v
			}
		} else if req.Params.Arguments != nil {
			args = fromGo(req.Params.Arguments)
		}
		fail := func(err error) *mcp.CallToolResult {
			msg := redact(err.Error())
			project, run := meta[metaProject], meta[metaRun]
			what := name + " error"
			text := "internal error: " + msg
			if isNodeError(err) {
				what, text = name+" refused", msg
			}
			a.Env.Log(what, "project", project, "run", run, "error", msg)
			return mcp.NewToolResultError(text)
		}
		defer func() {
			if r := recover(); r != nil {
				res = fail(fmt.Errorf("%v: %s", r, firstLine(debug.Stack())))
			}
		}()
		r, err := a.node(name)(ctx, a.schemas, args, meta)
		if err != nil {
			return fail(err), nil
		}
		out := redactAll(r.Output)
		return &mcp.CallToolResult{StructuredContent: json.RawMessage(jsJSON(out)), Content: []mcp.Content{mcp.NewTextContent(redact(r.Text))}}, nil
	}
}

func firstLine(b []byte) string {
	if i := bytes.IndexByte(b, '\n'); i >= 0 {
		return string(b[:i])
	}
	return string(b)
}

const emptySchema = `{"type":"object","properties":{}}`

func (a *App) mcpHandler(token string) http.Handler {
	p := a.Env.Preset
	ms := server.NewMCPServer("gosidian-notify", version, server.WithToolCapabilities(false))
	ms.AddTool(mcp.NewToolWithRawSchema("gosidian_manifest", "The plugin's manifest, for gosidian", json.RawMessage(emptySchema)),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			text := jsJSON(a.man)
			return &mcp.CallToolResult{StructuredContent: json.RawMessage(text), Content: []mcp.Content{mcp.NewTextContent(text)}}, nil
		})
	for _, n := range nodeNames {
		schema, _ := a.schemas.Get(n)
		ms.AddTool(mcp.NewToolWithRawSchema(n, describe(n, p), json.RawMessage(jsJSON(schema))), a.call(n))
	}
	h := server.NewStreamableHTTPServer(ms, server.WithStateLess(true), server.WithDisableLocalhostProtection(true),
		server.WithMaxRequestBodyBytes(maxRequest))
	known := map[string]bool{"gosidian_manifest": true, "send": true, "ask": true, "cancel": true}
	// The tools, in the order the plugin always gave them (mcp-go would
	// sort them by name).
	tools := []any{NewObj("name", "gosidian_manifest", "description", "The plugin's manifest, for gosidian", "inputSchema", NewObj("type", "object", "properties", NewObj()))}
	for _, n := range nodeNames {
		schema, _ := a.schemas.Get(n)
		tools = append(tools, NewObj("name", n, "description", describe(n, p), "inputSchema", schema))
	}
	toolList := NewObj("tools", tools)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, a.health())
			return
		case "/mcp":
		default:
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+token)) != 1 {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, "unauthorized")
			return
		}
		if r.Method == http.MethodPost {
			body, err := io.ReadAll(io.LimitReader(r.Body, maxRequest+1))
			if err == nil && len(body) > maxRequest {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				_, _ = io.WriteString(w, "too large")
				return
			}
			if err == nil && !json.Valid(body) {
				var probe any
				err = json.Unmarshal(body, &probe)
				if err == nil {
					err = errors.New("the body is not JSON")
				}
			}
			if err != nil {
				w.Header().Set("Content-Type", "text/plain")
				w.WriteHeader(http.StatusBadRequest)
				_, _ = io.WriteString(w, "bad request: "+redact(err.Error()))
				return
			}
			if answered(w, body, known, toolList) {
				return
			}
			r.Body = io.NopCloser(bytes.NewReader(body))
			r.ContentLength = int64(len(body))
		}
		h.ServeHTTP(w, r)
	})
}

// answered answers what the plugin answers itself: tools/list, its tools
// in their order, and a call of a tool it does not have as it always did,
// a result that is an error, "no tool <name>".
func answered(w http.ResponseWriter, body []byte, known map[string]bool, toolList *Obj) bool {
	var req struct {
		ID     json.RawMessage `json:"id"`
		Method string          `json:"method"`
		Params struct {
			Name *string `json:"name"`
		} `json:"params"`
	}
	if json.Unmarshal(body, &req) != nil || len(req.ID) == 0 || string(req.ID) == "null" {
		return false
	}
	var result *Obj
	switch {
	case req.Method == "tools/list":
		result = toolList
	case req.Method == "tools/call" && req.Params.Name != nil && !known[*req.Params.Name]:
		result = NewObj("content", []any{NewObj("type", "text", "text", "no tool "+*req.Params.Name)}, "isError", true)
	default:
		return false
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, jsJSON(NewObj("result", result, "jsonrpc", "2.0", "id", json.RawMessage(req.ID))))
	return true
}
