// Command gosidian-gesto is a gosidian plugin for Gesto: exercises written
// as text in a note (a ```gesto block of YAML), which an agent checks and
// looks at through the plugin's tools (catalog, validate, render), and a
// viewer page that plays them. The work is done by the `gesto` command of
// the image it builds on (gesto's own repository): the plugin runs it,
// keeps no data and reads no vault (gosidian docs/plugins.md).
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
)

// version is set at build time (-ldflags "-X main.version=…").
var version = "dev"

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}

func envInt(name string, def int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("%s=%q: a positive number", name, v)
	}
	return n, nil
}

func main() {
	port := env("PORT", "8000")
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(port))
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(port, log); err != nil {
		log.Error("gosidian-gesto", "err", err)
		os.Exit(1)
	}
}

// config reads the plugin's settings from the environment.
func config(log *slog.Logger) (*Plugin, error) {
	renders, err := envInt("GESTO_RENDERS", 2)
	if err != nil {
		return nil, err
	}
	secs, err := envInt("GESTO_TIMEOUT", 60)
	if err != nil {
		return nil, err
	}
	maxPixels, err := envInt("GESTO_MAX_PIXELS", 1_300_000)
	if err != nil {
		return nil, err
	}
	app, err := appConfig()
	if err != nil {
		return nil, err
	}
	g := &Gesto{Bin: env("GESTO_BIN", "/usr/local/bin/gesto"), Timeout: time.Duration(secs) * time.Second,
		renders: make(chan struct{}, renders), MaxPixels: maxPixels}
	return &Plugin{
		gesto: g, token: os.Getenv("GOSIDIAN_PLUGIN_TOKEN"), web: env("GESTO_WEB", "/usr/share/gesto/web"),
		ancestors: app.ancestors, app: app, log: log,
	}, nil
}

// appSettings say where the browsers reach the viewer, for the app the
// manifest offers to gosidian's windows.
type appSettings struct {
	// public is the plugin's address for the browsers (GESTO_PUBLIC_URL):
	// with it the manifest offers the app for the notes type: gesto.
	public string
	// alt are other addresses of it (GESTO_ALT_URLS), for browsers that
	// reach gosidian another way: at most 4, as gosidian takes them.
	alt []string
	// ancestors are gosidian's origins, the only pages that may frame the
	// viewer (GESTO_FRAME_ANCESTORS): required with GESTO_PUBLIC_URL.
	ancestors []string
	// title is the app's name in gosidian's windows (GESTO_APP_TITLE).
	title string
}

// fields splits a list on commas and spaces.
func fields(v string) []string {
	return strings.FieldsFunc(v, func(r rune) bool { return r == ',' || unicode.IsSpace(r) })
}

// address reads an http(s) address without a query: the trailing / goes.
func address(v string) (string, bool) {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || strings.ContainsAny(v, "?# '\"") {
		return v, false
	}
	return v, true
}

func appConfig() (appSettings, error) {
	a := appSettings{title: strings.TrimSpace(env("GESTO_APP_TITLE", "Gesto"))}
	if v := strings.TrimSpace(os.Getenv("GESTO_PUBLIC_URL")); v != "" {
		pub, ok := address(v)
		if !ok {
			return a, fmt.Errorf("GESTO_PUBLIC_URL %q: the address the browsers reach the plugin at, https://gesto.example.com", v)
		}
		a.public = pub
	}
	for _, v := range fields(os.Getenv("GESTO_ALT_URLS")) {
		alt, ok := address(v)
		if !ok {
			return a, fmt.Errorf("GESTO_ALT_URLS: %q is no address (https://gesto.example.com)", v)
		}
		a.alt = append(a.alt, alt)
	}
	if len(a.alt) > 4 {
		return a, errors.New("GESTO_ALT_URLS: at most 4 other addresses, as gosidian takes them")
	}
	if len(a.alt) > 0 && a.public == "" {
		return a, errors.New("GESTO_ALT_URLS without GESTO_PUBLIC_URL: the other addresses of which page?")
	}
	for _, v := range fields(os.Getenv("GESTO_FRAME_ANCESTORS")) {
		o, ok := address(v)
		if u, _ := url.Parse(o); !ok || u == nil || u.Path != "" {
			return a, fmt.Errorf("GESTO_FRAME_ANCESTORS: %q is no origin (https://vault.example.com)", v)
		}
		a.ancestors = append(a.ancestors, o)
	}
	if a.public != "" && len(a.ancestors) == 0 {
		return a, errors.New("GESTO_PUBLIC_URL without GESTO_FRAME_ANCESTORS: gosidian's origins may frame the app, no others")
	}
	if a.title == "" || len(a.title) > 64 {
		return a, errors.New("GESTO_APP_TITLE: the app's name, at most 64 bytes")
	}
	return a, nil
}

func run(port string, log *slog.Logger) error {
	p, err := config(log)
	if err != nil {
		return err
	}
	if p.token == "" {
		log.Warn("GOSIDIAN_PLUGIN_TOKEN is empty: /mcp answers anyone who reaches it")
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := p.Init(ctx); err != nil {
		return err
	}
	handler, err := p.Handler()
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: ":" + port, Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	log.Info("gosidian-gesto", "version", version, "gesto", p.engine, "port", port, "renders", cap(p.gesto.renders),
		"max_pixels", p.gesto.MaxPixels, "web", p.web, "frame_ancestors", p.ancestors, "app", p.app.public)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		return err
	}
	return nil
}

// healthcheck asks the running plugin for /health: 0 when it answers.
func healthcheck(port string) int {
	c := &http.Client{Timeout: 3 * time.Second}
	resp, err := c.Get("http://127.0.0.1:" + port + "/health")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}
