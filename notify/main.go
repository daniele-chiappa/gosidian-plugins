// Command gosidian-notify is a gosidian plugin that notifies the people
// and rooms of its preset (a Telegram chat or a topic of a group, an ntfy
// topic, an email address) from a pipeline, and takes their answer to a
// question back to the run. The plugin reads the files a pipeline hands it
// (a node's image), by reference, from gosidian only.
package main

import (
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"
)

func main() {
	if v := os.Getenv("PLUGIN_VERSION"); v != "" {
		version = v
	}
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	if err := run(); err != nil {
		stderrLog("gosidian-notify failed to start", NewObj("error", redact(err.Error())))
		os.Exit(1)
	}
}

// envPort reads a port of the environment.
func envPort(name string, def int) (int, error) {
	v := os.Getenv(name)
	if v == "" {
		return def, nil
	}
	f, err := strconv.ParseFloat(jsTrim(v), 64)
	if jsTrim(v) == "" {
		f, err = 0, nil
	}
	if err != nil || f < 0 || f != float64(int64(f)) {
		return 0, fmt.Errorf("%s: %s is not a whole number", name, v)
	}
	return int(f), nil
}

func run() error {
	file := os.Getenv("NOTIFY_PRESET")
	if file == "" {
		file = "/etc/gosidian-notify/preset.yaml"
	}
	p, err := loadPreset(file, os.LookupEnv)
	if err != nil {
		return err
	}
	port, err := envPort("PORT", 8000)
	if err != nil {
		return err
	}
	httpPort, err := envPort("NOTIFY_HTTP_PORT", 8080)
	if err != nil {
		return err
	}
	if os.Getuid() == 0 {
		stderrLog("running as root: the plugin needs no privilege, run it as a user (the image's is notify, 1000)", NewObj())
	}
	token := os.Getenv("GOSIDIAN_PLUGIN_TOKEN")
	app, err := Start(StartOptions{Preset: p, Token: token, Port: port, HTTPPort: httpPort})
	if err != nil {
		return err
	}
	var pub, gs, poll any
	if p.PublicURL != "" {
		pub = p.PublicURL
	}
	if p.GosidianAPI != "" {
		gs = p.GosidianAPI
	}
	if p.Channels.Telegram != nil {
		poll = p.Channels.Telegram.Poll
	}
	app.Env.Log("gosidian-notify ready", "name", p.Name, "version", version, "port", port, "http_port", httpPort, "public_url", pub,
		"gosidian", gs, "store", p.StoreDir, "channels", configured(p), "people", p.People.Len(), "rooms", p.Rooms.Len(),
		"time_zone", p.TimeZone, "telegram_updates", poll, "token", token != "")
	if p.PublicURL == "" {
		app.Env.Log("no NOTIFY_PUBLIC_URL (nor public_url in the preset): a question has no link, only Telegram's buttons")
	}
	if p.GosidianAPI == "" {
		app.Env.Log("no gosidian_url in the preset: ask is refused, and so is a note")
	}
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT)
	<-stop
	app.Close()
	return nil
}

// healthcheck asks the running plugin for /health: 0 when it answers.
func healthcheck() int {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}
	c := &http.Client{Timeout: 5 * time.Second}
	res, err := c.Get("http://127.0.0.1:" + port + "/health")
	if err != nil {
		return 1
	}
	res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return 1
	}
	return 0
}
