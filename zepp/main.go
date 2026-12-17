// Command gosidian-zepp is a gosidian plugin for the health and training
// data of a Zepp or Amazfit watch. It keeps a library of ZeppBridge
// (github.com/lingcang728/ZeppBridge), which its node sync fills from
// Zepp's cloud with the account's App Token, and reads it through
// ZeppBridge's own MCP server: its reads become tools of the agents of the
// projects the plugin is exposed in, and a node of the pipelines.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

// version is set at build time (-ldflags "-X main.version=…").
var version = "dev"

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck(port))
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if err := run(port, log); err != nil {
		log.Error("gosidian-zepp", "err", err)
		os.Exit(1)
	}
}

func run(port string, log *slog.Logger) error {
	set, err := LoadSettings(os.Getenv)
	if err != nil {
		return err
	}
	if set.Token == "" {
		log.Warn("GOSIDIAN_PLUGIN_TOKEN is empty: /mcp answers anyone who reaches it, the watch's data included")
	}
	if set.TZ == "" {
		log.Warn("TZ is not set: the library's days are UTC's, and a reading of 00:30 goes to the day before")
	}
	p := NewPlugin(set, log)
	if p.lib.current().AppToken == "" {
		log.Warn("no App Token, in ZEPPBRIDGE_APP_TOKEN or saved from gosidian's Settings: the library can be read, not synced")
	}
	defer p.Close()
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := p.Init(ctx); err != nil {
		return err
	}
	srv := &http.Server{Addr: ":" + port, Handler: p.Handler(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	// A library of an older ZeppBridge is upgraded while the plugin
	// answers: the reads find it ready seconds later.
	go func() {
		if _, err := p.lib.Upgrade(ctx); err != nil {
			log.Warn("the library could not be upgraded: reads answer schema_mismatch until a sync does it", "err", err)
		}
	}()
	log.Info("gosidian-zepp", "version", version, "zeppbridge", p.upstream, "name", set.Name, "port", port,
		"tools", len(p.tools), "projects", set.Projects, "routes", set.Routes, "library", p.lib.Exists())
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
