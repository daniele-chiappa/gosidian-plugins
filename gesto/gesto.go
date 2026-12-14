package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// Gesto runs the `gesto` command: one process a call, the exercise on its
// stdin, JSON on its stdout.
type Gesto struct {
	Bin     string
	Timeout time.Duration
	// MaxPixels caps a sheet: its cells shrink to fit.
	MaxPixels int
	// renders bounds the renders at once: lavapipe takes every CPU.
	renders chan struct{}
}

// ErrBusy is a render that waited its whole timeout for a slot.
var ErrBusy = errors.New("every render slot is busy: try again")

// run runs gesto with args and stdin; it gives back stdout and the exit
// code, an error only when the command did not run to its end.
func (g *Gesto) run(ctx context.Context, stdin []byte, args ...string) ([]byte, int, error) {
	ctx, cancel := context.WithTimeout(ctx, g.Timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, g.Bin, args...)
	cmd.Stdin = bytes.NewReader(stdin)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) && ctx.Err() == nil {
		code := exit.ExitCode()
		if code == 1 {
			// The exercise has errors: the report is on stdout.
			return out.Bytes(), code, nil
		}
		return nil, code, fmt.Errorf("gesto %s: %s", args[0], strings.TrimSpace(lastLine(errb.String())))
	}
	if ctx.Err() != nil {
		return nil, -1, fmt.Errorf("gesto %s: over %s", args[0], g.Timeout)
	}
	if err != nil {
		return nil, -1, fmt.Errorf("gesto %s: %w", args[0], err)
	}
	return out.Bytes(), 0, nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// Version is the command's version.
func (g *Gesto) Version(ctx context.Context) (string, error) {
	out, _, err := g.run(ctx, nil, "version")
	return strings.TrimSpace(string(out)), err
}

// Catalog is what an exercise can name, as JSON.
func (g *Gesto) Catalog(ctx context.Context) (json.RawMessage, error) {
	out, _, err := g.run(ctx, nil, "catalog")
	if err != nil {
		return nil, err
	}
	if !json.Valid(out) {
		return nil, errors.New("gesto catalog: not JSON")
	}
	return out, nil
}

// Exercise is a library exercise's note.
func (g *Gesto) Exercise(ctx context.Context, name string) (string, error) {
	out, _, err := g.run(ctx, nil, "exercises", name)
	return string(out), err
}

// Validate is the report on an exercise; ok says whether it has no error.
func (g *Gesto) Validate(ctx context.Context, exercise, body, build string) (json.RawMessage, bool, error) {
	args := []string{"validate", "-"}
	if body != "" {
		args = append(args, "--body", body)
	}
	if build != "" {
		args = append(args, "--build", build)
	}
	out, code, err := g.run(ctx, []byte(exercise), args...)
	if err != nil {
		return nil, false, err
	}
	if !json.Valid(out) {
		return nil, false, errors.New("gesto validate: not JSON")
	}
	return out, code == 0, nil
}

// RenderRequest is a contact sheet to draw: moments in columns, views in rows.
type RenderRequest struct {
	Exercise string
	Body     string
	// Build is a person's build as --build takes it (height=1.8,weight=82).
	Build string
	Views []string
	At    []string
	// Palette names the effort colours; "" is gesto's default (red).
	Palette string
	// Theme is the backdrop (dark, light), Look how the body shows (skin,
	// muscles), Pick a muscle or group picked out; "" for the defaults.
	Theme, Look, Pick string
}

// Render draws a sheet: the PNG and the command's summary (columns, rows,
// warnings); with ok false, the summary is the validation report.
func (g *Gesto) Render(ctx context.Context, r RenderRequest) (png []byte, summary json.RawMessage, ok bool, err error) {
	select {
	case g.renders <- struct{}{}:
		defer func() { <-g.renders }()
	case <-time.After(g.Timeout):
		return nil, nil, false, ErrBusy
	case <-ctx.Done():
		return nil, nil, false, ctx.Err()
	}
	dir, err := os.MkdirTemp("", "gesto-render-")
	if err != nil {
		return nil, nil, false, err
	}
	defer os.RemoveAll(dir)
	file := filepath.Join(dir, "sheet.png")
	args := []string{"render", "-", "--out", file, "--max-pixels", strconv.Itoa(g.MaxPixels)}
	if r.Body != "" {
		args = append(args, "--body", r.Body)
	}
	if r.Build != "" {
		args = append(args, "--build", r.Build)
	}
	if len(r.Views) > 0 {
		args = append(args, "--views", strings.Join(r.Views, ","))
	}
	if len(r.At) > 0 {
		args = append(args, "--at", strings.Join(r.At, ","))
	}
	for _, o := range [][2]string{{"--palette", r.Palette}, {"--theme", r.Theme}, {"--view", r.Look}, {"--pick", r.Pick}} {
		if o[1] != "" {
			args = append(args, o[0], o[1])
		}
	}
	out, code, err := g.run(ctx, []byte(r.Exercise), args...)
	if err != nil {
		return nil, nil, false, err
	}
	if !json.Valid(out) {
		return nil, nil, false, errors.New("gesto render: not JSON")
	}
	if code != 0 {
		return nil, out, false, nil
	}
	png, err = os.ReadFile(file)
	if err != nil {
		return nil, nil, false, fmt.Errorf("gesto render: no sheet: %w", err)
	}
	// The sheet's path means nothing to the caller.
	var m map[string]any
	if err := json.Unmarshal(out, &m); err == nil {
		delete(m, "files")
		if b, err := json.Marshal(m); err == nil {
			out = b
		}
	}
	return png, out, true, nil
}
