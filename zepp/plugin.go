package main

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// The _meta field gosidian names the project of a call with (gosidian
// docs/plugins.md).
const metaProject = "gosidian/project"

// Plugin is gosidian-zepp: the health and training data of a Zepp or
// Amazfit watch, kept by ZeppBridge in a library the plugin syncs, read by
// the agents (tools) and the pipelines (nodes).
type Plugin struct {
	set   Settings
	log   *slog.Logger
	child *Child
	lib   *Library
	tools []Tool
	// wearMu guards the file of the minutes worn.
	wearMu sync.Mutex
	// upstream is the version of ZeppBridge the image holds, as its MCP
	// says it.
	upstream string
	// site and about are the app's page and references, with
	// ZEPP_PUBLIC_URL only.
	site  *Site
	about *About
}

// NewPlugin is the plugin of its settings; Init reads ZeppBridge's tools.
func NewPlugin(set Settings, log *slog.Logger) *Plugin {
	return &Plugin{set: set, log: log, child: NewChild(set, log), lib: NewLibrary(set, log)}
}

// Init asks zeppbridge-mcp for its tools, which it lists with or without
// a library, and makes the plugin's of them.
func (p *Plugin) Init(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, p.set.CallTimeout)
	defer cancel()
	list, err := p.child.Call(ctx, "tools/list", map[string]any{})
	if err != nil {
		return err
	}
	tools, err := buildTools(list, p.set.Routes)
	if err != nil {
		return err
	}
	p.tools = tools
	var info struct {
		ServerInfo struct {
			Version string `json:"version"`
		} `json:"serverInfo"`
	}
	_ = json.Unmarshal(p.child.info, &info)
	p.upstream = info.ServerInfo.Version
	if p.set.PublicURL == "" {
		return nil
	}
	if p.site, err = OpenSite(p.set.SiteDir, p.set.FrameAncestors); err != nil {
		return err
	}
	if p.about, err = OpenAbout(p.set.LicensesDir, p.upstream, p.set.FrameAncestors); err != nil {
		return err
	}
	return nil
}

// Close ends the child and lets the page's build go.
func (p *Plugin) Close() {
	p.child.Close()
	if p.site != nil {
		_ = p.site.Close()
	}
}

// app is the manifest's app: the page of the notes type: zepp, which reads
// the plugin's tools through gosidian's window (the bridge tools/1).
func (p *Plugin) app() map[string]any {
	app := map[string]any{"name": "zepp", "title": p.set.AppTitle, "url": p.set.PublicURL + "/app/",
		"note_type": "zepp", "bridge": "tools/1", "engine": "ZeppBridge " + p.upstream,
		"description": "Shows the watch's recent days, sleep, trends and workouts, as the note's frontmatter asks"}
	if len(p.set.AltURLs) > 0 {
		alt := make([]string, 0, len(p.set.AltURLs))
		for _, u := range p.set.AltURLs {
			alt = append(alt, u+"/app/")
		}
		app["alt_urls"] = alt
	}
	return app
}

func object(required []string, props map[string]any) map[string]any {
	o := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func (p *Plugin) syncSchema() map[string]any {
	return object(nil, map[string]any{
		"mode": map[string]any{"type": "string", "enum": []string{"incremental", "history"}, "default": "incremental",
			"description": "incremental: what changed since the last sync; history: the days back, to fill a library"},
		"days":       map[string]any{"type": "integer", "minimum": 1, "maximum": 3650, "default": 90, "description": "history: the days back"},
		"max_chunks": map[string]any{"type": "integer", "minimum": 1, "maximum": 720, "default": 24, "description": "history: the most chunks of a run; the next run goes on"},
	})
}

func (p *Plugin) readSchema() map[string]any {
	names := make([]string, 0, len(p.tools))
	for _, t := range p.tools {
		names = append(names, t.Name)
	}
	return object([]string{"tool"}, map[string]any{
		"tool":      map[string]any{"type": "string", "enum": names, "description": "The read, one of the plugin's tools"},
		"arguments": map[string]any{"type": "object", "description": "Its arguments, as the tool's schema says"},
	})
}

const statusDescription = "When the library was last synced from Zepp and how it went, stream by stream, read without the network: whether there is a library, the token is set, the region."

// Manifest is what the plugin says of itself.
func (p *Plugin) Manifest() map[string]any {
	tools := make([]any, 0, len(p.tools)+1)
	for _, t := range p.tools {
		tools = append(tools, map[string]any{"name": t.Name, "access": "read", "description": t.Description, "input_schema": t.Schema})
	}
	tools = append(tools, map[string]any{"name": "sync_status", "access": "read", "description": statusDescription,
		"input_schema": object(nil, map[string]any{})})
	// The account's settings, which gosidian's Settings read and save for
	// the owner (the plugin's tab): internal tools, no agent's.
	for _, t := range settingsTools {
		tools = append(tools, map[string]any{"name": t.name, "access": t.access, "internal": true, "description": t.description,
			"input_schema": object(nil, map[string]any{})})
	}
	nodes := []any{
		map[string]any{"name": "sync", "tool": "sync", "input_schema": p.syncSchema(),
			"description": "Pulls the watch's data from Zepp into the library: what changed since the last sync, or the days back. status is ok, partial (a stream failed, what was written stays) or busy (another sync held the library)",
			"output_schema": object(nil, map[string]any{"status": map[string]any{"type": "string"}, "recordsWritten": map[string]any{"type": "integer"},
				"streams": map[string]any{"type": "array"}})},
		map[string]any{"name": "day", "tool": "day", "input_schema": daySchema(),
			"description":   "A day's note of the watch, in markdown, for a diary: the night that ended that morning (sleep, stages, readiness, resting heart rate and HRV against the user's baselines) and the day before (steps, stress, load, workouts); what the watch did not measure is not written",
			"output_schema": object(nil, map[string]any{"date": map[string]any{"type": "string"}, "markdown": map[string]any{"type": "string"}})},
		map[string]any{"name": "periods", "tool": "periods", "input_schema": periodsSchema(),
			"description": "The days, the weeks (Monday to Sunday) or the months that end with the current one, with the fields and the text of a note for a database of each. A day: its night (sleep, its times and stages, awakenings, readiness, resting heart rate and HRV against the user's baselines), its activity, how long the watch was worn, its workouts. A week or a month: the average, the least and the greatest of each value over the days that have one, the difference from the period before, the load and the workouts; steps and stress only from the days over and worn at least min_worn_hours. The periods must start in the last 90 days; skip_empty leaves out those without a measured day",
			"output_schema": object(nil, map[string]any{"by": map[string]any{"type": "string"}, "periods": map[string]any{"type": "array"},
				"left_out": map[string]any{"type": "array"}, "empty": map[string]any{"type": "array"}})},
		map[string]any{"name": "read", "tool": "read", "input_schema": p.readSchema(),
			"description":   "One of the plugin's reads of the library, as an agent calls it: get_training_context, get_metric_series, list_workouts…",
			"output_schema": map[string]any{"type": "object"}},
	}
	desc := "A Zepp or Amazfit watch's health and training data, synced from Zepp by ZeppBridge"
	if p.upstream != "" {
		desc += " " + p.upstream
	}
	m := map[string]any{
		"name": p.set.Name, "version": version, "gosidian": 1, "description": desc,
		"nodes": nodes, "tools": tools,
		"settings":    map[string]any{"schema": p.set.settingsSchema(), "get": "settings_get", "set": "settings_set", "test": "settings_test"},
		"permissions": map[string]any{"files": false, "network": p.set.networkHosts()},
	}
	if p.site != nil {
		m["apps"] = []any{p.app()}
	}
	return m
}

func result(v any) (*mcp.CallToolResult, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return mcp.NewToolResultStructured(json.RawMessage(b), string(b)), nil
}

// check refuses a call of a project the settings leave out.
func (p *Plugin) check(req mcp.CallToolRequest) (string, error) {
	project := ""
	if req.Params.Meta != nil {
		if s, ok := req.Params.Meta.AdditionalFields[metaProject].(string); ok && utf8.ValidString(s) && len(s) <= 255 {
			project = s
		}
	}
	if !p.set.allowed(project) {
		if project == "" {
			return "", errors.New("the call names no project (gosidian/project in its _meta), and ZEPP_PROJECTS lets only some answer")
		}
		return "", fmt.Errorf("project %q may not read this watch's data (ZEPP_PROJECTS)", project)
	}
	return project, nil
}

// read calls one of the plugin's reads of the library, for an agent, a
// pipeline or the app: a missing value is null, never 0.
func (p *Plugin) read(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	out, err := p.readLibrary(ctx, name, args)
	if err == nil && name == "get_training_context" {
		err = p.contextWorn(ctx, out, defaultMinWorn, time.Now())
	}
	if err != nil {
		return nil, err
	}
	return out, nil
}

// readLibrary calls one of ZeppBridge's reads. A training context's zeros
// are still to be told apart by how long the watch was worn (contextWorn).
func (p *Plugin) readLibrary(ctx context.Context, name string, args map[string]any) (map[string]any, error) {
	known := false
	for _, t := range p.tools {
		if t.Name == name {
			known = true
			break
		}
	}
	if !known {
		return nil, fmt.Errorf("%q is none of the plugin's reads", name)
	}
	if name == "get_workout_series" && args["section"] == "route" && !p.set.Routes {
		return nil, errors.New("the GPS route is not given out (ZEPP_ROUTES)")
	}
	if !p.lib.Exists() {
		return nil, errors.New("the library is empty: no sync has run yet (the node zepp.sync, in a pipeline)")
	}
	if args == nil {
		args = map[string]any{}
	}
	ctx, cancel := context.WithTimeout(ctx, p.set.CallTimeout)
	defer cancel()
	raw, err := p.child.Call(ctx, "tools/call", map[string]any{"name": name, "arguments": args})
	if err != nil {
		return nil, err
	}
	return cleanResult(name, raw)
}

func (p *Plugin) handleRead(name string) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		project, err := p.check(req)
		if err != nil {
			return mcp.NewToolResultError(err.Error()), nil
		}
		start := time.Now()
		out, err := p.read(ctx, name, req.GetArguments())
		if err != nil {
			p.log.Warn(name, "project", project, "err", err, "ms", time.Since(start).Milliseconds())
			return mcp.NewToolResultError(err.Error()), nil
		}
		p.log.Info(name, "project", project, "ms", time.Since(start).Milliseconds())
		return result(out)
	}
}

func (p *Plugin) handleReadNode(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if _, err := p.check(req); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	args := req.GetArguments()
	name, _ := args["tool"].(string)
	in, _ := args["arguments"].(map[string]any)
	out, err := p.read(ctx, name, in)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return result(out)
}

func intArg(args map[string]any, key string) (int, error) {
	v, ok := args[key]
	if !ok || v == nil {
		return 0, nil
	}
	f, ok := v.(float64)
	if !ok || f != float64(int(f)) {
		return 0, fmt.Errorf("%s: a whole number", key)
	}
	return int(f), nil
}

func (p *Plugin) handleSync(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	project, err := p.check(req)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	args := req.GetArguments()
	var o SyncOptions
	o.Mode, _ = args["mode"].(string)
	if o.Days, err = intArg(args, "days"); err == nil {
		o.MaxChunks, err = intArg(args, "max_chunks")
	}
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	report, err := p.lib.Sync(ctx, o)
	// The reads open the library afresh after a sync: the first one may
	// have made it. A sync of the days back may bring heart-rate samples
	// of days whose minutes worn are cached.
	p.child.Restart()
	if o.Mode == "history" {
		p.dropWearCache()
	}
	if report != nil {
		englishTextsIn(report)
	}
	if err != nil {
		p.log.Warn("sync", "project", project, "err", err)
		return mcp.NewToolResultError(err.Error()), nil
	}
	return result(report)
}

func daySchema() map[string]any {
	return object(nil, map[string]any{
		"date":    map[string]any{"type": "string", "description": "The day, YYYY-MM-DD, in the plugin's time zone; default today: its night and the day before"},
		"lang":    map[string]any{"type": "string", "enum": []string{"it", "en"}, "default": "it", "description": "The language of the note"},
		"heading": map[string]any{"type": "string", "description": "The heading; default Dati dell'orologio, or Watch data"},
		"level":   map[string]any{"type": "integer", "minimum": 1, "maximum": 6, "default": 2, "description": "The heading's level"},
	})
}

func (p *Plugin) handleDay(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if _, err := p.check(req); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	args := req.GetArguments()
	var o DayOptions
	o.Date, _ = args["date"].(string)
	o.Lang, _ = args["lang"].(string)
	o.Heading, _ = args["heading"].(string)
	var err error
	if o.Level, err = intArg(args, "level"); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	out, err := p.Day(ctx, o, time.Now())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return result(out)
}

func periodsSchema() map[string]any {
	return object(nil, map[string]any{
		"by":    map[string]any{"type": "string", "enum": []string{"day", "week", "month"}, "default": "week", "description": "Days, weeks (Monday to Sunday) or months"},
		"count": map[string]any{"type": "integer", "minimum": 1, "maximum": 90, "default": 1, "description": "How many periods, the current one the last; those that start more than 90 days ago are left out"},
		"min_worn_hours": map[string]any{"type": "number", "minimum": 1, "maximum": 24, "default": 12,
			"description": "A day that is over and was worn less is partial: its steps and stress stay out of the averages (its night counts)"},
		"lang": map[string]any{"type": "string", "enum": []string{"it", "en"}, "default": "it", "description": "The language of the titles and the text"},
		"skip_empty": map[string]any{"type": "boolean", "default": false,
			"description": "Leave out the periods without a measured day (listed in empty), so that a database of periods gets no empty rows"},
	})
}

func (p *Plugin) handlePeriods(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if _, err := p.check(req); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	args := req.GetArguments()
	var o PeriodOptions
	o.By, _ = args["by"].(string)
	o.Lang, _ = args["lang"].(string)
	o.SkipEmpty, _ = args["skip_empty"].(bool)
	if v, ok := args["min_worn_hours"]; ok && v != nil {
		f, ok := v.(float64)
		if !ok {
			return mcp.NewToolResultError("min_worn_hours: a number of hours"), nil
		}
		o.MinWornHours = f
	}
	var err error
	if o.Count, err = intArg(args, "count"); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	out, err := p.Periods(ctx, o, time.Now())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return result(out)
}

func (p *Plugin) handleStatus(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	if _, err := p.check(req); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	out, err := p.lib.Status(ctx)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return result(out)
}

func rawSchema(m map[string]any) json.RawMessage {
	b, _ := json.Marshal(m)
	return b
}

// Handler serves the plugin: MCP at /mcp for gosidian (with its token),
// /health, and with ZEPP_PUBLIC_URL the app's page at /app/ and its
// references at /app/about, for gosidian's windows.
func (p *Plugin) Handler() http.Handler {
	ms := server.NewMCPServer("gosidian-zepp", version, server.WithToolCapabilities(false))
	ms.AddTool(mcp.NewTool("gosidian_manifest", mcp.WithDescription("The plugin's manifest, for gosidian")),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) { return result(p.Manifest()) })
	for _, t := range p.tools {
		ms.AddTool(mcp.NewToolWithRawSchema(t.Name, t.Description, rawSchema(t.Schema)), p.handleRead(t.Name))
	}
	ms.AddTool(mcp.NewToolWithRawSchema("sync_status", statusDescription, rawSchema(object(nil, map[string]any{}))), p.handleStatus)
	ms.AddTool(mcp.NewToolWithRawSchema("sync", "Pulls the watch's data from Zepp into the library", rawSchema(p.syncSchema())), p.handleSync)
	ms.AddTool(mcp.NewToolWithRawSchema("read", "One of the plugin's reads of the library", rawSchema(p.readSchema())), p.handleReadNode)
	ms.AddTool(mcp.NewToolWithRawSchema("day", "A day's note of the watch, for a diary", rawSchema(daySchema())), p.handleDay)
	ms.AddTool(mcp.NewToolWithRawSchema("periods", "The days, the weeks or the months of the library, with their averages", rawSchema(periodsSchema())), p.handlePeriods)
	for _, t := range settingsTools {
		ms.AddTool(mcp.NewToolWithRawSchema(t.name, t.description, rawSchema(object(nil, map[string]any{}))), t.handler(p))
	}
	mcpH := server.NewStreamableHTTPServer(ms)
	mux := http.NewServeMux()
	mux.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.set.Token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+p.set.Token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mcpH.ServeHTTP(w, r)
	}))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "version": version, "zeppbridge": p.upstream,
			"library": p.lib.Exists()})
	})
	if p.site != nil {
		// /app redirects to /app/: the page's addresses are relative.
		mux.Handle("/app/", http.StripPrefix("/app", p.site))
		mux.Handle("/app/about", p.about)
	}
	return securityHeaders(mux)
}

// securityHeaders are those of every answer: no sniffing, no referrer,
// and no frame but for the page and its references, whose CSP names
// gosidian's origins.
func securityHeaders(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		if !strings.HasPrefix(r.URL.Path, "/app/") {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		h.ServeHTTP(w, r)
	})
}
