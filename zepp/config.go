package main

import (
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Settings are the plugin's, from its environment.
type Settings struct {
	// Name is the one gosidian registers the plugin with (ZEPP_NAME,
	// default zepp).
	Name string
	// Token is the one gosidian calls /mcp with (GOSIDIAN_PLUGIN_TOKEN).
	Token string
	// DataDir is ZeppBridge's library: zepp.db and auth.json
	// (ZEPPBRIDGE_DATA_DIR, default /data).
	DataDir string
	// BinDir holds zeppbridge-cli and zeppbridge-mcp (ZEPP_BIN_DIR, default
	// /usr/local/bin).
	BinDir string
	// AppToken is the Zepp App Token of the advanced connection
	// (ZEPPBRIDGE_APP_TOKEN): only the sync gets it, never the reads.
	AppToken string
	// UserID is the Zepp account's user ID (ZEPP_USER_ID), which auth.json
	// keeps beside the region host.
	UserID string
	// RegionHost is the account's API host (ZEPP_REGION_HOST), an
	// https://api-mifit*.zepp.com or *.huami.com origin; empty: the sync
	// tries the known ones until one takes the token.
	RegionHost string
	// Projects are the only projects whose calls the plugin answers
	// (ZEPP_PROJECTS, comma-separated); empty: any project gosidian calls
	// it for.
	Projects []string
	// Routes lets a workout's GPS route out (ZEPP_ROUTES=true); off, the
	// section route of get_workout_series is refused.
	Routes bool
	// SyncTimeout bounds a sync (ZEPP_SYNC_TIMEOUT, seconds, default 900).
	SyncTimeout time.Duration
	// CallTimeout bounds a read of the library (ZEPP_CALL_TIMEOUT, seconds,
	// default 60).
	CallTimeout time.Duration
	// TZ is the time zone the library's days are in (TZ): ZeppBridge keeps
	// local days, so a container left on UTC files a reading of 00:30
	// under the day before.
	TZ string
	// PublicURL is the address the browsers reach the plugin at
	// (ZEPP_PUBLIC_URL): with it the manifest offers the app for the notes
	// type: zepp, which gosidian's windows open from it.
	PublicURL string
	// AltURLs are other addresses of the plugin (ZEPP_ALT_URLS,
	// comma-separated), for browsers that reach gosidian another way.
	AltURLs []string
	// FrameAncestors are gosidian's origins, the only pages that may show
	// the app in a frame (ZEPP_FRAME_ANCESTORS, comma-separated): required
	// with ZEPP_PUBLIC_URL.
	FrameAncestors []string
	// SiteDir holds the page's build (ZEPP_SITE_DIR, default
	// /usr/share/gosidian-zepp/site).
	SiteDir string
	// LicensesDir holds the licenses the image keeps, which the app's
	// references read (ZEPP_LICENSES_DIR, default /licenses).
	LicensesDir string
	// AppTitle is the app's title in gosidian's windows (ZEPP_APP_TITLE,
	// default Orologio).
	AppTitle string
}

var pluginName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)

// address reads an address the browsers reach the plugin at: http or
// https, a host, no query, no fragment, no credentials.
func address(v string) (string, bool) {
	v = strings.TrimRight(strings.TrimSpace(v), "/")
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || strings.HasSuffix(v, "?") || strings.HasSuffix(v, "#") {
		return v, false
	}
	return v, true
}

func seconds(getenv func(string) string, key string, def int) (time.Duration, error) {
	v := strings.TrimSpace(getenv(key))
	if v == "" {
		return time.Duration(def) * time.Second, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 || n > 86400 {
		return 0, fmt.Errorf("%s %q: seconds, 1 to 86400", key, v)
	}
	return time.Duration(n) * time.Second, nil
}

func list(v string) []string {
	var out []string
	for _, s := range strings.Split(v, ",") {
		if s = strings.TrimSpace(s); s != "" {
			out = append(out, s)
		}
	}
	return out
}

// LoadSettings reads the environment.
func LoadSettings(getenv func(string) string) (Settings, error) {
	s := Settings{Name: getenv("ZEPP_NAME"), Token: getenv("GOSIDIAN_PLUGIN_TOKEN"),
		DataDir: getenv("ZEPPBRIDGE_DATA_DIR"), BinDir: getenv("ZEPP_BIN_DIR"),
		AppToken: strings.TrimSpace(getenv("ZEPPBRIDGE_APP_TOKEN")), UserID: strings.TrimSpace(getenv("ZEPP_USER_ID")),
		Projects: list(getenv("ZEPP_PROJECTS")), TZ: getenv("TZ"), SiteDir: getenv("ZEPP_SITE_DIR"),
		LicensesDir: getenv("ZEPP_LICENSES_DIR"), AppTitle: strings.TrimSpace(getenv("ZEPP_APP_TITLE"))}
	if s.Name == "" {
		s.Name = "zepp"
	}
	if !pluginName.MatchString(s.Name) || s.Name == "memory" {
		return s, fmt.Errorf("ZEPP_NAME %q: the name gosidian registers the plugin with (lower-case letters, digits and -)", s.Name)
	}
	if s.DataDir == "" {
		s.DataDir = "/data"
	}
	if !filepath.IsAbs(s.DataDir) {
		return s, fmt.Errorf("ZEPPBRIDGE_DATA_DIR %q: an absolute path", s.DataDir)
	}
	if s.BinDir == "" {
		s.BinDir = "/usr/local/bin"
	}
	if s.SiteDir == "" {
		s.SiteDir = "/usr/share/gosidian-zepp/site"
	}
	if s.LicensesDir == "" {
		s.LicensesDir = "/licenses"
	}
	if s.AppTitle == "" {
		s.AppTitle = "Orologio"
	}
	if len(s.AppTitle) > 64 {
		return s, errors.New("ZEPP_APP_TITLE: at most 64 characters")
	}
	if s.UserID != "" && (len(s.UserID) > 256 || strings.ContainsAny(s.UserID, "/\\\n\r\t")) {
		return s, errors.New("ZEPP_USER_ID: the account's user ID, as watchface.zepp.com gives it (userid)")
	}
	if h := strings.TrimSpace(getenv("ZEPP_REGION_HOST")); h != "" {
		host, err := regionHost(h)
		if err != nil {
			return s, fmt.Errorf("ZEPP_REGION_HOST: %w", err)
		}
		s.RegionHost = host
	}
	switch strings.ToLower(strings.TrimSpace(getenv("ZEPP_ROUTES"))) {
	case "", "0", "false", "no":
	case "1", "true", "yes":
		s.Routes = true
	default:
		return s, errors.New("ZEPP_ROUTES: true or false")
	}
	var err error
	if s.SyncTimeout, err = seconds(getenv, "ZEPP_SYNC_TIMEOUT", 900); err != nil {
		return s, err
	}
	if s.CallTimeout, err = seconds(getenv, "ZEPP_CALL_TIMEOUT", 60); err != nil {
		return s, err
	}
	if v := getenv("ZEPP_PUBLIC_URL"); strings.TrimSpace(v) != "" {
		pub, ok := address(v)
		if !ok {
			return s, fmt.Errorf("ZEPP_PUBLIC_URL %q: the address the browsers reach the plugin at, https://zepp.example.com", pub)
		}
		s.PublicURL = pub
	}
	for _, o := range list(getenv("ZEPP_ALT_URLS")) {
		alt, ok := address(o)
		if !ok {
			return s, fmt.Errorf("ZEPP_ALT_URLS: %q is no address (https://zepp.example.com)", alt)
		}
		s.AltURLs = append(s.AltURLs, alt)
	}
	if len(s.AltURLs) > 4 {
		return s, errors.New("ZEPP_ALT_URLS: at most 4 other addresses, as gosidian takes them")
	}
	if len(s.AltURLs) > 0 && s.PublicURL == "" {
		return s, errors.New("ZEPP_ALT_URLS without ZEPP_PUBLIC_URL: the other addresses of which page?")
	}
	for _, o := range list(getenv("ZEPP_FRAME_ANCESTORS")) {
		o = strings.TrimRight(o, "/")
		u, err := url.Parse(o)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.Path != "" || u.User != nil ||
			u.RawQuery != "" || strings.ContainsAny(o, " ;,'\"?#") {
			return s, fmt.Errorf("ZEPP_FRAME_ANCESTORS: %q is no origin (https://vault.example.com)", o)
		}
		s.FrameAncestors = append(s.FrameAncestors, u.Scheme+"://"+u.Host)
	}
	if s.PublicURL != "" && len(s.FrameAncestors) == 0 {
		return s, errors.New("ZEPP_FRAME_ANCESTORS: gosidian's address, the only page that may show the app in a frame")
	}
	return s, nil
}

// regionHosts are the API hosts of Zepp's regions that ZeppBridge takes,
// Europe's first: the sync tries them in this order when ZEPP_REGION_HOST
// is not set.
var regionHosts = []string{
	"https://api-mifit-de2.huami.com",
	"https://api-mifit-de.huami.com",
	"https://api-mifit-de.zepp.com",
	"https://api-mifit.huami.com",
	"https://api-mifit.zepp.com",
	"https://api-mifit-us.huami.com",
	"https://api-mifit-us2.huami.com",
	"https://api-mifit-us3.zepp.com",
	"https://api-mifit-sg.huami.com",
	"https://api-mifit-sg2.huami.com",
	"https://api-mifit-in.huami.com",
	"https://api-mifit-cn.huami.com",
	"https://api-mifit-cn2.huami.com",
	"https://api-mifit-cn.zepp.com",
	"https://api-mifit-cn2.zepp.com",
	"https://api-mifit-cn3.zepp.com",
}

// regionHost checks a host as ZeppBridge does: an https origin, no port,
// api-mifit*.zepp.com or api-mifit*.huami.com.
func regionHost(v string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(v))
	if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
		(u.Path != "" && u.Path != "/") || u.Port() != "" {
		return "", fmt.Errorf("%q: an https origin, https://api-mifit-de2.huami.com", v)
	}
	host := strings.ToLower(u.Hostname())
	if !strings.HasPrefix(host, "api-mifit") || !(strings.HasSuffix(host, ".zepp.com") || strings.HasSuffix(host, ".huami.com")) {
		return "", fmt.Errorf("%q: api-mifit*.zepp.com or api-mifit*.huami.com", v)
	}
	return "https://" + host, nil
}

// allowed says whether the plugin answers a call of a project.
func (s Settings) allowed(project string) bool {
	if len(s.Projects) == 0 {
		return true
	}
	for _, p := range s.Projects {
		if p == project {
			return true
		}
	}
	return false
}

// networkHosts are the hosts the plugin's sync calls, for the manifest:
// the one set, or every region's.
func (s Settings) networkHosts() []string {
	hosts := regionHosts
	if s.RegionHost != "" {
		hosts = []string{s.RegionHost}
	}
	out := make([]string, 0, len(hosts))
	for _, h := range hosts {
		out = append(out, strings.TrimPrefix(h, "https://"))
	}
	return out
}
