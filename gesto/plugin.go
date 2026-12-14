package main

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Plugin is gosidian-gesto: the tools catalog, validate, render and preview
// for the agents, and the viewer's page.
type Plugin struct {
	gesto     *Gesto
	token     string
	web       string
	ancestors []string
	app       appSettings
	log       *slog.Logger
	// engine is the gesto command's version; catalog its catalogue, read
	// once at start.
	engine  string
	catalog json.RawMessage
}

// maxExercise is the most bytes of an exercise (a whole note, prose
// included): ten times a long one.
const maxExercise = 64 << 10

var views = []string{"front", "threequarter", "side", "back", "top", "high", "below"}

// palettes are the effort colours gesto knows, the default first.
var palettes = []string{"red", "amber", "blue", "purple", "green"}

const paletteProp = `"palette": {"type": "string", "enum": ["red", "amber", "blue", "purple", "green"],
    "description": "The colours of the muscles' effort, from light work to full effort; default red"},
  "theme": {"type": "string", "enum": ["dark", "light"], "description": "The backdrop: dark (default) or light, for a note shown in a light theme"},
  "look": {"type": "string", "enum": ["skin", "muscles"],
    "description": "skin (default): only the muscles at work show; muscles: every muscle in a muted tone with its outline, the effort over it"},
  "pick": {"type": "string", "pattern": "^[a-z][a-z_]{0,47}$",
    "description": "A muscle or a group (catalog's muscles and groups; _l or _r for one side) picked out: the rest of the body turns grey"}`

const exerciseProp = `"exercise": {"type": "string", "maxLength": 65536,
    "description": "The exercise: the YAML of a gesto block, or the whole note that holds one (the first block is read)"},
  "body": {"type": "string", "enum": ["male", "female"], "description": "The body: the exercise's preset by default, else male"},
  "build": {"type": "object", "additionalProperties": false, "properties": {
      "height": {"type": "number", "minimum": 0.5, "maximum": 2.5, "description": "Metres"},
      "weight": {"type": "number", "minimum": 10, "maximum": 300, "description": "Kilograms"},
      "muscle": {"type": "number", "minimum": 0, "maximum": 1, "description": "0 little, 0.5 average, 1 much"},
      "shape": {"type": "object", "additionalProperties": {"type": "number", "minimum": -1, "maximum": 1},
        "description": "A person's proportions, each -1..1 (0 the build's own), as the catalog's guide names them (waist, hips, thigh…): the photo wizard's"}},
    "description": "A person's build on the body, in place of the block's build: what is left out stays the preset's. The report's body_m and body_kg say what the body became, a warning at build.* what could not be had"}`

var validateSchema = json.RawMessage(`{"type": "object", "required": ["exercise"], "properties": {` + exerciseProp + `}}`)

var renderSchema = json.RawMessage(`{"type": "object", "required": ["exercise"], "properties": {` + exerciseProp + `,
  "views": {"type": "array", "maxItems": 4, "items": {"type": "string", "enum": ["front", "threequarter", "side", "back", "top", "high", "below"]},
    "description": "The rows of the sheet, one a view: top looks straight down (the feet's turn-out), high from above at three quarters, below from under the floor (the chest in a push-up); default threequarter and side"},
  "at": {"type": "array", "maxItems": 12, "items": {"type": "string", "maxLength": 64},
    "description": "The columns, one a moment: a pose's name (where a phase reaches it) or seconds into the repetition (\"1.5\"); default every pose, in the phases' order"},
  ` + paletteProp + `}}`)

var previewSchema = json.RawMessage(`{"type": "object", "required": ["exercise"], "properties": {` + exerciseProp + `,
  "name": {"type": "string", "pattern": "^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$",
    "description": "The picture's file name without .png: the note's name, e.g. squat; default gesto"},
  "views": {"type": "array", "maxItems": 4, "items": {"type": "string", "enum": ["front", "threequarter", "side", "back", "top", "high", "below"]},
    "description": "The rows, one a view, as for render; default threequarter alone, a picture that fits at the top of a note"},
  "at": {"type": "array", "maxItems": 12, "items": {"type": "string", "maxLength": 64},
    "description": "The columns, one a moment, as for render; default every pose"},
  ` + paletteProp + `}}`)

var emptySchema = json.RawMessage(`{"type": "object", "properties": {}}`)

var exerciseSchema = json.RawMessage(`{"type": "object", "required": ["name"], "properties": {
  "name": {"type": "string", "pattern": "^[a-z0-9][a-z0-9-]{0,63}$", "description": "The exercise's name, as the catalog's exercises list it"}}}`)

// exerciseName is a library exercise's name.
var exerciseName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

// previewName is a picture's name: the note's, without .png.
var previewName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// previewGuide is what the plugin adds to the catalogue's guide: the
// preview is gosidian's, the gesto command has none.
const previewGuide = "In gosidian, once the exercise validates, preview draws it and keeps the picture among the project's attachments: " +
	"put the `line` of its result at the top of the note, under the frontmatter, in place of an earlier preview's line (it starts with " +
	"![Gesto:), so the note shows the exercise where it is read. Draw it again after a change; render shows you the picture."

const (
	catalogDescription = "How to write a Gesto exercise and everything it can name: a short guide (angles, signs, phases, tempo, contacts, muscles), " +
		"the joints with their degrees of freedom and limits, the muscles and their groups (keys with Italian and English names), " +
		"the contact sites, the equipment, the phase kinds, the library's exercises. Read it before writing an exercise. An exercise is YAML in a ```gesto block of a note type: gesto."
	exerciseDescription = "One exercise of Gesto's library (the catalog's exercises list them): its whole note, the ```gesto block that validates " +
		"cleanly and the text that explains it. Start from the nearest one and change it, or copy it into a note."
	validateDescription = "Checks a Gesto exercise and solves its motion: errors with their place (poses.bottom.hip_l.flexion…), and what the body " +
		"does: each pose's pelvis pitch, contacts and the IK it needed, balance (cm of the centre of mass inside the support), the lowest part, " +
		"the phases' timing and the muscles at work. Warnings flag angles that miss the contacts, a body that would fall, parts under the floor. " +
		"Run it after every change; ok is false while there are errors."
	renderDescription = "Draws a Gesto exercise as one PNG to look at: one column a moment (its poses by default), one row a view (three-quarter and side " +
		"by default), the muscles coloured by their activation (skin, amber, red) on a floor with a 10 cm grid. Look at it to check the movement " +
		"reads as the exercise. An exercise with errors is not drawn: the result is its report."
	previewDescription = "Draws a Gesto exercise as the picture of its note and keeps it among the project's attachments: one row (three-quarter) " +
		"by default, one column a pose. The result's line is the picture's markdown: put it at the top of the note, under the frontmatter, " +
		"in place of an earlier preview's line (it starts with ![Gesto:). Run it when the exercise validates, and again after a change; " +
		"to look at the picture yourself, render it. An exercise with errors is not drawn."
)

// Init reads the command's version and catalogue.
func (p *Plugin) Init(ctx context.Context) error {
	v, err := p.gesto.Version(ctx)
	if err != nil {
		return err
	}
	cat, err := p.gesto.Catalog(ctx)
	if err != nil {
		return err
	}
	p.engine, p.catalog = v, withPreviewGuide(cat)
	return nil
}

// withPreviewGuide adds previewGuide to the catalogue's guide; a catalogue
// it cannot read stays as it is.
func withPreviewGuide(cat json.RawMessage) json.RawMessage {
	var m map[string]any
	if err := json.Unmarshal(cat, &m); err != nil {
		return cat
	}
	guide, _ := m["guide"].([]any)
	m["guide"] = append(guide, previewGuide)
	b, err := json.Marshal(m)
	if err != nil {
		return cat
	}
	return b
}

// Manifest is what the plugin says of itself.
func (p *Plugin) Manifest() map[string]any {
	tool := func(name, access, desc string, schema json.RawMessage) map[string]any {
		return map[string]any{"name": name, "access": access, "description": desc, "input_schema": schema}
	}
	m := map[string]any{
		"name": "gesto", "version": version, "gosidian": 1,
		"description": "Gesto " + p.engine + ": exercises written as text in a note, checked and drawn as a moving body with its muscles",
		"tools": []any{
			tool("catalog", "read", catalogDescription, emptySchema),
			tool("exercise", "read", exerciseDescription, exerciseSchema),
			tool("validate", "read", validateDescription, validateSchema),
			tool("render", "read", renderDescription, renderSchema),
			// write: gosidian keeps the picture it gives back among the
			// project's attachments (from gosidian v2.189.0).
			tool("preview", "write", previewDescription, previewSchema),
		},
		"permissions": map[string]any{"files": false, "network": []string{}},
	}
	if p.app.public != "" {
		m["apps"] = []any{p.appEntry()}
	}
	return m
}

// appEntry is the manifest's app: the viewer for the notes type: gesto,
// which shows the note's ```gesto block as a moving body and saves it
// through gosidian's window (the bridge block/1). inline: gosidian frames
// it inside the notes too, read-only, in place of each ```gesto block
// (gosidian v2.190.0; an earlier one ignores the field).
func (p *Plugin) appEntry() map[string]any {
	app := map[string]any{"name": "gesto", "title": p.app.title, "url": p.app.public + "/app/",
		"note_type": "gesto", "bridge": "block/1", "block": "gesto", "inline": true, "engine": "gesto " + p.engine,
		"description": "Plays the note's exercise as a body with its muscles at work, and saves the gesto block you edit"}
	if len(p.app.alt) > 0 {
		alt := make([]string, 0, len(p.app.alt))
		for _, u := range p.app.alt {
			alt = append(alt, u+"/app/")
		}
		app["alt_urls"] = alt
	}
	return app
}

func structured(raw json.RawMessage) *mcp.CallToolResult {
	return mcp.NewToolResultStructured(raw, string(raw))
}

func (p *Plugin) handleManifest(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	b, err := json.Marshal(p.Manifest())
	if err != nil {
		return nil, err
	}
	return structured(b), nil
}

func (p *Plugin) handleCatalog(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return structured(p.catalog), nil
}

func (p *Plugin) handleExercise(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	name, _ := req.GetArguments()["name"].(string)
	if !exerciseName.MatchString(name) {
		return mcp.NewToolResultError("name: an exercise's name, as the catalog's exercises list it"), nil
	}
	note, err := p.gesto.Exercise(ctx, name)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return mcp.NewToolResultText(note), nil
}

// exerciseArgs reads the arguments every exercise tool takes: the
// exercise, the body and its build (as gesto's --build takes it, or "").
func exerciseArgs(args map[string]any) (exercise, body, build string, err error) {
	exercise, _ = args["exercise"].(string)
	if exercise == "" {
		return "", "", "", errors.New("exercise: the YAML of a gesto block, or the note that holds one")
	}
	if len(exercise) > maxExercise {
		return "", "", "", fmt.Errorf("exercise: %d bytes, at most %d", len(exercise), maxExercise)
	}
	if v, ok := args["body"]; ok && v != nil {
		body, _ = v.(string)
		if body != "male" && body != "female" {
			return "", "", "", errors.New("body: male or female")
		}
	}
	if build, err = buildArg(args["build"]); err != nil {
		return "", "", "", err
	}
	return exercise, body, build, nil
}

// buildField is a key of a build with its range.
type buildField struct {
	key    string
	lo, hi float64
}

// buildFields are a build's keys, in the order --build writes them.
var buildFields = []buildField{{"height", 0.5, 2.5}, {"weight", 10, 300}, {"muscle", 0, 1}}

// shapeKeys are a build's proportions, in the order gesto has them
// (gesto_core::shape::LOCALS).
var shapeKeys = []string{
	"neck", "neck_length", "shoulders", "bust", "underbust", "waist", "hips", "belly", "buttocks",
	"torso_length", "waist_to_hip", "upperarm", "upperarm_length", "forearm_length",
	"thigh", "thigh_length", "calf", "shin_length",
}

// buildArg is the build argument as gesto's --build takes it
// (height=1.8,weight=82,waist=0.3): "" when there is none.
func buildArg(v any) (string, error) {
	if v == nil {
		return "", nil
	}
	m, ok := v.(map[string]any)
	if !ok {
		return "", errors.New("build: an object with height (m), weight (kg), muscle (0..1), shape")
	}
	for k := range m {
		if k != "shape" && !slices.ContainsFunc(buildFields, func(f buildField) bool { return f.key == k }) {
			return "", fmt.Errorf("build.%s: height, weight, muscle or shape", k)
		}
	}
	var parts []string
	for _, f := range buildFields {
		x, ok := m[f.key]
		if !ok || x == nil {
			continue
		}
		n, ok := x.(float64)
		if !ok || n < f.lo || n > f.hi {
			return "", fmt.Errorf("build.%s: a number from %g to %g", f.key, f.lo, f.hi)
		}
		parts = append(parts, f.key+"="+strconv.FormatFloat(n, 'g', 6, 64))
	}
	if s, ok := m["shape"]; ok && s != nil {
		shape, ok := s.(map[string]any)
		if !ok {
			return "", errors.New("build.shape: an object of proportions, each -1..1")
		}
		for k := range shape {
			if !slices.Contains(shapeKeys, k) {
				return "", fmt.Errorf("build.shape.%s: one of %s", k, strings.Join(shapeKeys, ", "))
			}
		}
		for _, k := range shapeKeys {
			x, ok := shape[k]
			if !ok || x == nil {
				continue
			}
			n, ok := x.(float64)
			if !ok || n < -1 || n > 1 {
				return "", fmt.Errorf("build.shape.%s: a number from -1 to 1", k)
			}
			parts = append(parts, k+"="+strconv.FormatFloat(n, 'g', 6, 64))
		}
	}
	return strings.Join(parts, ","), nil
}

// muscleKey is a muscle's or a group's key, as the catalog has them.
var muscleKey = regexp.MustCompile(`^[a-z][a-z_]{0,47}$`)

// enumArg is the value of one of `allowed` asked for, "" for the default.
func enumArg(args map[string]any, name string, allowed []string) (string, error) {
	v, ok := args[name]
	if !ok || v == nil {
		return "", nil
	}
	s, _ := v.(string)
	if !contains(allowed, s) {
		return "", fmt.Errorf("%s: one of %v", name, allowed)
	}
	return s, nil
}

// lookArgs is how the sheet looks: palette, theme, look and the muscle
// picked out, each "" for the default.
func lookArgs(args map[string]any, r *RenderRequest) error {
	var err error
	if r.Palette, err = enumArg(args, "palette", palettes); err != nil {
		return err
	}
	if r.Theme, err = enumArg(args, "theme", []string{"dark", "light"}); err != nil {
		return err
	}
	if r.Look, err = enumArg(args, "look", []string{"skin", "muscles"}); err != nil {
		return err
	}
	if v, ok := args["pick"]; ok && v != nil {
		r.Pick, _ = v.(string)
		if !muscleKey.MatchString(r.Pick) {
			return errors.New("pick: a muscle's or a group's key, as the catalog has them")
		}
	}
	return nil
}

func stringList(args map[string]any, name string, max int, allowed []string) ([]string, error) {
	v, ok := args[name]
	if !ok || v == nil {
		return nil, nil
	}
	list, ok := v.([]any)
	if !ok || len(list) > max {
		return nil, fmt.Errorf("%s: a list of at most %d", name, max)
	}
	out := make([]string, 0, len(list))
	for _, x := range list {
		s, ok := x.(string)
		if !ok || s == "" || len(s) > 64 {
			return nil, fmt.Errorf("%s: strings of 1 to 64 characters", name)
		}
		for _, c := range s {
			if c == ',' || c < ' ' {
				return nil, fmt.Errorf("%s: %q has a comma or a control character", name, s)
			}
		}
		if allowed != nil && !contains(allowed, s) {
			return nil, fmt.Errorf("%s: %q is not one of %v", name, s, allowed)
		}
		out = append(out, s)
	}
	return out, nil
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func (p *Plugin) handleValidate(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	exercise, body, build, err := exerciseArgs(req.GetArguments())
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	report, _, err := p.gesto.Validate(ctx, exercise, body, build)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	return structured(report), nil
}

func (p *Plugin) handleRender(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	exercise, body, build, err := exerciseArgs(args)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	vs, err := stringList(args, "views", 4, views)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	at, err := stringList(args, "at", 12, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	rr := RenderRequest{Exercise: exercise, Body: body, Build: build, Views: vs, At: at}
	if err := lookArgs(args, &rr); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	png, summary, ok, err := p.gesto.Render(ctx, rr)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if !ok {
		return mcp.NewToolResultError("The exercise has errors, so it is not drawn; its report: " + string(summary)), nil
	}
	return mcp.NewToolResultImage(string(summary), base64.StdEncoding.EncodeToString(png), "image/png"), nil
}

// handlePreview draws the note's picture and gives it back as a file,
// <name>.png, which gosidian keeps among the project's attachments; the
// result's line links it by that name, which gosidian rewrites as the
// attachment's address, and its text (Gesto: <name>) lets an agent find
// an earlier preview in the note.
func (p *Plugin) handlePreview(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	args := req.GetArguments()
	exercise, body, build, err := exerciseArgs(args)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	name := "gesto"
	if v, ok := args["name"]; ok && v != nil {
		name, _ = v.(string)
		if !previewName.MatchString(name) {
			return mcp.NewToolResultError("name: 1 to 64 letters, digits, - or _, starting with a letter or a digit, without .png"), nil
		}
	}
	vs, err := stringList(args, "views", 4, views)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if vs == nil {
		vs = []string{"threequarter"}
	}
	at, err := stringList(args, "at", 12, nil)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	rr := RenderRequest{Exercise: exercise, Body: body, Build: build, Views: vs, At: at}
	if err := lookArgs(args, &rr); err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	png, summary, ok, err := p.gesto.Render(ctx, rr)
	if err != nil {
		return mcp.NewToolResultError(err.Error()), nil
	}
	if !ok {
		return mcp.NewToolResultError("The exercise has errors, so it is not drawn; its report: " + string(summary)), nil
	}
	var m map[string]any
	if err := json.Unmarshal(summary, &m); err != nil {
		m = map[string]any{}
	}
	m["line"] = "![Gesto: " + name + "](" + name + ".png)"
	m["put"] = "line at the top of the note, under the frontmatter, in place of an earlier preview's line (it starts with ![Gesto:)"
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	res := structured(b)
	res.Content = append(res.Content, mcp.NewEmbeddedResource(mcp.BlobResourceContents{
		URI: "file:///" + name + ".png", MIMEType: "image/png", Blob: base64.StdEncoding.EncodeToString(png)}))
	return res, nil
}

// Handler serves /mcp (with the bearer token), /health and the viewer.
func (p *Plugin) Handler() (http.Handler, error) {
	ms := server.NewMCPServer("gosidian-gesto", version, server.WithToolCapabilities(false))
	ms.AddTool(mcp.NewTool("gosidian_manifest", mcp.WithDescription("The plugin's manifest, for gosidian")), p.handleManifest)
	ms.AddTool(mcp.NewToolWithRawSchema("catalog", catalogDescription, emptySchema), p.handleCatalog)
	ms.AddTool(mcp.NewToolWithRawSchema("exercise", exerciseDescription, exerciseSchema), p.handleExercise)
	ms.AddTool(mcp.NewToolWithRawSchema("validate", validateDescription, validateSchema), p.handleValidate)
	ms.AddTool(mcp.NewToolWithRawSchema("render", renderDescription, renderSchema), p.handleRender)
	ms.AddTool(mcp.NewToolWithRawSchema("preview", previewDescription, previewSchema), p.handlePreview)
	mcpH := server.NewStreamableHTTPServer(ms)
	site, err := OpenSite(p.web, p.ancestors)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if p.token != "" && subtle.ConstantTimeCompare([]byte(r.Header.Get("Authorization")), []byte("Bearer "+p.token)) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mcpH.ServeHTTP(w, r)
	}))
	mux.HandleFunc("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"status":"ok","version":%q,"gesto":%q}`+"\n", version, p.engine)
	})
	mux.Handle("/", site)
	return mux, nil
}
