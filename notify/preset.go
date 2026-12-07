package main

// The preset of a notify plugin: who may be notified (the people, the
// groups of people, the rooms), on which channels (Telegram, ntfy, email,
// their credentials in files), the time zone of the quiet hours, the limits
// (lengths, messages an hour, the grouping window, how long a question
// waits) and the texts the people read. A node names people, groups and
// rooms of the preset, never an address: an unknown name is refused. One
// container serves one preset, and registers in gosidian under its name.

import (
	"errors"
	"fmt"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // the time zones, whatever the image has
	"unicode"
)

// The channels, in the order the plugin tries them.
var channelNames = []string{"telegram", "ntfy", "email"}

var priorities = []string{"low", "normal", "high", "urgent"}

// Quiet hours, in minutes of the day in the preset's time zone: from
// included, to excluded; from > to crosses midnight.
type Quiet struct {
	From int
	To   int
	Text string
}

// Person is one of the preset's people.
type Person struct {
	Name string
	// Telegram is the person's user id: the chat of their private messages
	// with the bot, and who they are when they press a button in a group.
	Telegram *int64
	Ntfy     string
	Email    string
	Quiet    *Quiet
}

// RoomTelegram is a room's group: topics maps a topic's name, lower case,
// to its message_thread_id; names keeps the name as the preset writes it.
type RoomTelegram struct {
	Chat          int64
	Topics        *ordered[int64]
	Names         map[string]string
	AutoTopics    bool
	MaxAutoTopics int
}

// RoomNtfy is a room's topic; topics maps a room's topic, lower case, to
// an ntfy topic of its own; the others go to topic, tagged with their name.
type RoomNtfy struct {
	Topic  string
	Topics *ordered[string]
}

// Room is one of the preset's rooms.
type Room struct {
	Name     string
	Telegram *RoomTelegram
	Ntfy     *RoomNtfy
	Email    string
	Quiet    *Quiet
}

// TelegramConfig: poll, the plugin takes the bot's updates (getUpdates,
// long polling), for the buttons of a question. A bot has one consumer
// only.
type TelegramConfig struct {
	TokenFile   string
	APIURL      string
	Poll        bool
	PollTimeout int
}

// NtfyConfig is the ntfy server.
type NtfyConfig struct {
	Server    string
	TokenFile string
}

// EmailConfig is the SMTP server.
type EmailConfig struct {
	Host         string
	Port         int
	Security     string
	UserFile     string
	PasswordFile string
	From         string
}

// Channels are the preset's channels; nil, not configured.
type Channels struct {
	Telegram *TelegramConfig
	Ntfy     *NtfyConfig
	Email    *EmailConfig
}

// Has says whether a channel is configured.
func (c Channels) Has(name string) bool {
	switch name {
	case "telegram":
		return c.Telegram != nil
	case "ntfy":
		return c.Ntfy != nil
	case "email":
		return c.Email != nil
	}
	return false
}

// TextLimits: the most of a message on each channel (ntfy's in bytes, the
// others' in characters).
type TextLimits struct {
	Telegram int
	Ntfy     int
	Email    int
}

// Of is a channel's.
func (t TextLimits) Of(c string) int {
	switch c {
	case "telegram":
		return t.Telegram
	case "ntfy":
		return t.Ntfy
	}
	return t.Email
}

// PerHour: the messages a person, a room and a channel get in an hour.
type PerHour struct {
	Person  int
	Room    int
	Channel int
}

// Limits are the preset's limits. The durations are seconds and the image
// bytes, numbers as the preset gives them.
type Limits struct {
	Title       int
	Text        TextLimits
	PerHour     PerHour
	GroupWindow float64
	Expires     float64
	MaxExpires  float64
	Held        int
	Image       float64
}

// defaultStrings are the texts the people read, by default.
var defaultStrings = [][2]string{
	{"lang", "en"},
	{"page_title", "A question for you"},
	{"answering_as", "Answering as {person}"},
	{"open_link", "Open the link"},
	{"recorded", "Recorded: {choice}. Thank you."},
	{"decided", "Already decided by {person}: {choice}."},
	{"expired", "This question has expired."},
	{"withdrawn", "This question was withdrawn."},
	{"not_found", "This link is not valid, or it has expired."},
	{"not_allowed", "You cannot answer this question."},
	{"answer", "Answer"},
	{"answer_at", "Answer: {url}"},
	{"outcome", "{choice}: {person}"},
	{"outcome_expired", "Expired"},
	{"outcome_withdrawn", "Withdrawn"},
	{"digest", "{count} notifications while quiet"},
	{"grouped", "{title} (+{count})"},
	{"more", "… and {count} more"},
	{"high", "[high]"},
	{"urgent", "[URGENT]"},
	{"image", "[image]"},
}

// Preset is a checked preset, its defaults filled in.
type Preset struct {
	Name        string
	Description string
	// PublicURL is where a person's browser reaches the reply page (the
	// HTTP port), without a trailing slash; empty: a question has no link,
	// only Telegram's buttons.
	PublicURL string
	// GosidianURL is gosidian's web UI, for a node's note; the resume_url
	// of a question must be gosidian's. GosidianAPI is where the plugin
	// reaches gosidian to resume a run, default GosidianURL.
	GosidianURL string
	GosidianAPI string
	TimeZone    string
	Location    *time.Location
	StoreDir    string
	Channels    Channels
	People      *ordered[*Person]
	Groups      *ordered[[]string]
	Rooms       *ordered[*Room]
	Limits      Limits
	Strings     map[string]string
}

// S is one of the texts the people read.
func (p *Preset) S(name string) string { return p.Strings[name] }

const (
	namePattern  = `^[a-z0-9][a-z0-9_.-]{0,31}$`
	ntfyPattern  = `^[A-Za-z0-9_-]{1,64}$`
	emailPattern = `^[^\s@<>()",;:\\\[\]]{1,64}@[A-Za-z0-9.-]{1,253}$`
	defaultStore = "/var/lib/gosidian-notify"
	day          = 86400
	mib          = 1 << 20
	// maxImage is the most limits.image may be: what Telegram takes of a
	// file a bot sends (50 MB; a photo, 10 MB, goes as a file past it).
	maxImage = 50e6
)

var defaultLimits = Limits{
	Title:       200,
	Text:        TextLimits{Telegram: 4000, Ntfy: 3500, Email: 20000},
	PerHour:     PerHour{Person: 30, Room: 60, Channel: 300},
	GroupWindow: 600,
	Expires:     day,
	MaxExpires:  7 * day,
	Held:        100,
	Image:       8 * mib,
}

func presetSchema() *Obj {
	duration := func() *Obj { return NewObj("type", []any{"integer", "string"}) }
	quiet := func() *Obj {
		return NewObj("type", "string", "pattern", `^\s*\d{1,2}:\d{2}\s*-\s*\d{1,2}:\d{2}\s*$`)
	}
	file := func() *Obj { return NewObj("type", "string", "pattern", `^/[^\x00-\x1f]{0,1023}$`) }
	ntfyTopic := func() *Obj { return NewObj("type", "string", "pattern", ntfyPattern) }
	email := func() *Obj { return NewObj("type", "string", "pattern", emailPattern) }
	integer := func(min, max float64) *Obj { return NewObj("type", "integer", "minimum", min, "maximum", max) }
	stringProps := NewObj()
	for _, kv := range defaultStrings {
		stringProps.Set(kv[0], NewObj("type", "string", "maxLength", 300.0, "pattern", `^[^\x00-\x1f\x7f]*$`))
	}
	return NewObj(
		"type", "object",
		"additionalProperties", false,
		"required", []any{"name"},
		"properties", NewObj(
			"name", NewObj("type", "string", "pattern", `^[a-z0-9][a-z0-9-]{0,62}$`),
			"description", NewObj("type", "string"),
			"public_url", NewObj("type", "string"),
			"gosidian_url", NewObj("type", "string"),
			"gosidian_api", NewObj("type", "string"),
			"time_zone", NewObj("type", "string", "minLength", 1.0, "maxLength", 64.0),
			"store_dir", NewObj("type", "string", "pattern", `^/[^\x00-\x1f]{0,1023}$`),
			"channels", NewObj(
				"type", "object",
				"additionalProperties", false,
				"properties", NewObj(
					"telegram", NewObj(
						"type", "object",
						"additionalProperties", false,
						"required", []any{"token_file"},
						"properties", NewObj(
							"token_file", file(),
							"api_url", NewObj("type", "string"),
							"poll", NewObj("type", "boolean"),
							"poll_timeout", integer(1, 50),
						),
					),
					"ntfy", NewObj(
						"type", "object",
						"additionalProperties", false,
						"required", []any{"server"},
						"properties", NewObj("server", NewObj("type", "string"), "token_file", file()),
					),
					"email", NewObj(
						"type", "object",
						"additionalProperties", false,
						"required", []any{"host", "from"},
						"properties", NewObj(
							"host", NewObj("type", "string", "pattern", `^[A-Za-z0-9_.:-]{1,253}$`),
							"port", integer(1, 65535),
							"security", NewObj("enum", []any{"starttls", "tls", "none"}),
							"user_file", file(),
							"password_file", file(),
							"from", NewObj("type", "string", "minLength", 3.0, "maxLength", 200.0, "pattern", `^[^\x00-\x1f\x7f]+$`),
						),
					),
				),
			),
			"people", NewObj(
				"type", "object",
				"propertyNames", NewObj("pattern", namePattern),
				"additionalProperties", NewObj(
					"type", "object",
					"additionalProperties", false,
					"properties", NewObj(
						"telegram", NewObj("type", "integer", "minimum", 1.0),
						"ntfy", ntfyTopic(),
						"email", email(),
						"quiet", quiet(),
					),
				),
			),
			"groups", NewObj(
				"type", "object",
				"propertyNames", NewObj("pattern", namePattern),
				"additionalProperties", NewObj("type", "array", "minItems", 1.0, "items", NewObj("type", "string"), "uniqueItems", true),
			),
			"rooms", NewObj(
				"type", "object",
				"propertyNames", NewObj("pattern", namePattern),
				"additionalProperties", NewObj(
					"type", "object",
					"additionalProperties", false,
					"properties", NewObj(
						"telegram", NewObj(
							"type", "object",
							"additionalProperties", false,
							"required", []any{"chat"},
							"properties", NewObj(
								"chat", NewObj("type", "integer"),
								"topics", NewObj("type", "object", "additionalProperties", NewObj("type", "integer", "minimum", 1.0)),
								"auto_topics", NewObj("type", "boolean"),
								"max_auto_topics", integer(1, 1000),
							),
						),
						"ntfy", NewObj("anyOf", []any{
							ntfyTopic(),
							NewObj(
								"type", "object",
								"additionalProperties", false,
								"required", []any{"topic"},
								"properties", NewObj(
									"topic", ntfyTopic(),
									"topics", NewObj("type", "object", "additionalProperties", ntfyTopic()),
								),
							),
						}),
						"email", email(),
						"quiet", quiet(),
					),
				),
			),
			"limits", NewObj(
				"type", "object",
				"additionalProperties", false,
				"properties", NewObj(
					"title", integer(10, 1000),
					"text", NewObj(
						"type", "object",
						"additionalProperties", false,
						"properties", NewObj("telegram", integer(100, 4096), "ntfy", integer(100, 4096), "email", integer(100, 1000000)),
					),
					"per_hour", NewObj(
						"type", "object",
						"additionalProperties", false,
						"properties", NewObj("person", integer(1, 100000), "room", integer(1, 100000), "channel", integer(1, 1000000)),
					),
					"group_window", duration(),
					"expires", duration(),
					"max_expires", duration(),
					"held", integer(1, 10000),
					"image", NewObj("type", []any{"integer", "string"}),
				),
			),
			"strings", NewObj("type", "object", "additionalProperties", false, "properties", stringProps),
		),
	)
}

var (
	durationRE = regexp.MustCompile(`^([0-9]+)[` + jsSpace + `]*(s|m|h|d)?$`)
	sizeRE     = regexp.MustCompile(`^([0-9]+)[` + jsSpace + `]*(B|KiB|MiB|GiB|KB|MB|GB)?$`)
	quietRE    = regexp.MustCompile(`^[` + jsSpace + `]*([0-9]{1,2}):([0-9]{2})[` + jsSpace + `]*-[` + jsSpace + `]*([0-9]{1,2}):([0-9]{2})[` + jsSpace + `]*$`)
)

// isWhole is Number.isInteger.
func isWhole(v any) (float64, bool) {
	f, ok := v.(float64)
	return f, ok && !math.IsInf(f, 0) && !math.IsNaN(f) && f == math.Trunc(f)
}

// seconds reads a duration: a number of seconds, or "90s", "10m", "12h", "3d".
func seconds(v any, what string) (float64, error) {
	if f, ok := isWhole(v); ok && f > 0 {
		return f, nil
	}
	var m []string
	if s, ok := v.(string); ok {
		m = durationRE.FindStringSubmatch(jsTrim(s))
	}
	if m == nil {
		return 0, fmt.Errorf("%s: %s is not a duration (seconds, or 90s, 10m, 12h, 3d)", what, jsJSON(v))
	}
	unit := map[string]float64{"": 1, "s": 1, "m": 60, "h": 3600, "d": day}[m[2]]
	f, _ := strconv.ParseFloat(m[1], 64)
	n := f * unit
	if n <= 0 {
		return 0, fmt.Errorf("%s: the duration is zero", what)
	}
	return n, nil
}

// bytesOf reads a size: a number of bytes, or "512KiB", "8MiB", "10MB".
func bytesOf(v any, what string) (float64, error) {
	if f, ok := isWhole(v); ok && f > 0 {
		return f, nil
	}
	var m []string
	if s, ok := v.(string); ok {
		m = sizeRE.FindStringSubmatch(jsTrim(s))
	}
	if m == nil {
		return 0, fmt.Errorf("%s: %s is not a size (bytes, or 512KiB, 8MiB, 10MB)", what, jsJSON(v))
	}
	unit := map[string]float64{"": 1, "B": 1, "KiB": 1 << 10, "MiB": 1 << 20, "GiB": 1 << 30, "KB": 1e3, "MB": 1e6, "GB": 1e9}[m[2]]
	f, _ := strconv.ParseFloat(m[1], 64)
	n := f * unit
	if n <= 0 {
		return 0, fmt.Errorf("%s: the size is zero", what)
	}
	return n, nil
}

// jsRound is Math.round.
func jsRound(f float64) float64 { return math.Floor(f + 0.5) }

// formatBytes says a size in its largest binary unit.
func formatBytes(n float64) string {
	if n >= 1<<20 {
		return jsNumber(jsRound(n/(1<<20)*10)/10) + " MiB"
	}
	if n >= 1<<10 {
		return jsNumber(jsRound(n/(1<<10)*10)/10) + " KiB"
	}
	return jsNumber(n) + " bytes"
}

// formatDuration says a number of seconds in its largest whole unit.
func formatDuration(s float64) string {
	for _, u := range []struct {
		unit string
		n    float64
	}{{"d", day}, {"h", 3600}, {"m", 60}} {
		if math.Mod(s, u.n) == 0 {
			return jsNumber(s/u.n) + u.unit
		}
	}
	return jsNumber(s) + "s"
}

// parseQuiet reads "22:00-07:00".
func parseQuiet(v, what string) (*Quiet, error) {
	m := quietRE.FindStringSubmatch(v)
	n := func(i int) int { x, _ := strconv.Atoi(m[i]); return x }
	if m == nil || n(1) > 23 || n(3) > 23 || n(2) > 59 || n(4) > 59 {
		return nil, fmt.Errorf("%s: %s is not hours like 22:00-07:00", what, jsString(v))
	}
	from, to := n(1)*60+n(2), n(3)*60+n(4)
	if from == to {
		return nil, fmt.Errorf("%s: %s starts and ends at the same time", what, v)
	}
	hm := func(x int) string { return fmt.Sprintf("%02d:%02d", x/60, x%60) }
	return &Quiet{From: from, To: to, Text: hm(from) + "-" + hm(to)}, nil
}

// httpURL checks an address of the preset: http(s), no query, fragment or
// credentials, no trailing slash.
func httpURL(v, what string) (string, error) {
	if v == "" {
		return "", nil
	}
	u, err := parseURL(v, nil)
	if err != nil {
		return "", fmt.Errorf("%s: %s is not an address", what, jsString(v))
	}
	if u.scheme != "http" && u.scheme != "https" {
		return "", fmt.Errorf("%s: %s is not http(s)", what, v)
	}
	if u.search() != "" || u.hash() != "" || u.username != "" || u.password != "" {
		return "", fmt.Errorf("%s: %s has a query, a fragment or credentials", what, v)
	}
	return strings.TrimRight(u.origin()+u.pathname(), "/"), nil
}

var offsetZone = regexp.MustCompile(`^([+-])([01][0-9]|2[0-3])(?::?([0-5][0-9]))?$`)

// loadTimeZone finds a time zone as JavaScript's Intl does: an IANA name
// (in any case), or an offset like +01:00.
func loadTimeZone(tz string) (*time.Location, bool) {
	if tz == "" || tz == "Local" || strings.ContainsAny(tz, "\x00") {
		return nil, false
	}
	if m := offsetZone.FindStringSubmatch(tz); m != nil {
		h, _ := strconv.Atoi(m[2])
		mi, _ := strconv.Atoi(m[3] + "0")
		off := h*3600 + mi/10*60
		if m[1] == "-" {
			off = -off
		}
		return time.FixedZone(tz, off), true
	}
	for _, name := range []string{tz, titleZone(tz), strings.ToUpper(tz)} {
		if loc, err := time.LoadLocation(name); err == nil && name != "Local" {
			return loc, true
		}
	}
	return nil, false
}

// titleZone writes a zone's name as the database does: Europe/Rome,
// America/New_York, America/Port-au-Prince is left to the first try.
func titleZone(tz string) string {
	b := []rune(strings.ToLower(tz))
	up := true
	for i, r := range b {
		if up {
			b[i] = unicode.ToUpper(r)
		}
		up = r == '/' || r == '_' || r == '-'
	}
	return string(b)
}

func checkTimeZone(tz, what string) (*time.Location, error) {
	loc, ok := loadTimeZone(tz)
	if !ok {
		return nil, fmt.Errorf("%s: %s is not a time zone (Europe/Rome, UTC…)", what, jsString(tz))
	}
	return loc, nil
}

// envLookup is how a preset reads the environment.
type envLookup func(string) (string, bool)

func getStr(o *Obj, k string) (string, bool) {
	v, ok := o.Get(k)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func getObj(o *Obj, k string) *Obj {
	v, _ := o.Get(k)
	x, _ := v.(*Obj)
	return x
}

func getNum(o *Obj, k string) (float64, bool) {
	v, ok := o.Get(k)
	if !ok {
		return 0, false
	}
	f, ok := v.(float64)
	return f, ok
}

// truthy is JavaScript's truthiness, for what the preset gives.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}

// parsePreset checks a preset (YAML) and fills in its defaults; the
// environment gives public_url (NOTIFY_PUBLIC_URL) when the preset does not.
func parsePreset(text, file string, env envLookup) (*Preset, error) {
	if env == nil {
		env = os.LookupEnv
	}
	parsed, err := parseYAML(text)
	if err != nil {
		return nil, err
	}
	if parsed == nil {
		parsed = NewObj()
	}
	if msg := validateSchema(presetSchema(), parsed, "preset", false); msg != "" {
		return nil, fmt.Errorf("%s: %s", file, msg)
	}
	raw := parsed.(*Obj)
	p := &Preset{}
	fail := func(format string, a ...any) (*Preset, error) {
		return nil, fmt.Errorf(file+": "+format, a...)
	}
	rc := getObj(raw, "channels")
	if rc == nil {
		rc = NewObj()
	}
	if t := getObj(rc, "telegram"); t != nil {
		tf, _ := getStr(t, "token_file")
		api, ok := getStr(t, "api_url")
		if !ok {
			api = "https://api.telegram.org"
		}
		apiURL, err := httpURL(api, file+": channels.telegram.api_url")
		if err != nil {
			return nil, err
		}
		poll := true
		if v, ok := t.Get("poll"); ok {
			poll, _ = v.(bool)
		}
		pt := 50
		if v, ok := getNum(t, "poll_timeout"); ok {
			pt = int(v)
		}
		p.Channels.Telegram = &TelegramConfig{TokenFile: tf, APIURL: apiURL, Poll: poll, PollTimeout: pt}
	}
	if n := getObj(rc, "ntfy"); n != nil {
		s, _ := getStr(n, "server")
		server, err := httpURL(s, file+": channels.ntfy.server")
		if err != nil {
			return nil, err
		}
		if server == "" {
			return fail("channels.ntfy.server is empty")
		}
		tf, _ := getStr(n, "token_file")
		p.Channels.Ntfy = &NtfyConfig{Server: server, TokenFile: tf}
	}
	if e := getObj(rc, "email"); e != nil {
		// STARTTLS, required, unless the preset says otherwise: port 465 is
		// TLS from the start; none is for a relay on the LAN, or a test's
		// Mailpit.
		port, hasPort := getNum(e, "port")
		security, ok := getStr(e, "security")
		if !ok {
			security = "starttls"
			if hasPort && port == 465 {
				security = "tls"
			}
		}
		uf, _ := getStr(e, "user_file")
		pf, _ := getStr(e, "password_file")
		if (uf != "") != (pf != "") {
			return fail("channels.email: user_file and password_file go together")
		}
		if !hasPort {
			port = 587
			if security == "tls" {
				port = 465
			} else if security == "none" {
				port = 25
			}
		}
		host, _ := getStr(e, "host")
		from, _ := getStr(e, "from")
		cfg := &EmailConfig{Host: host, Port: int(port), Security: security, From: from}
		if uf != "" {
			cfg.UserFile, cfg.PasswordFile = uf, pf
		}
		p.Channels.Email = cfg
	}
	if p.Channels.Telegram == nil && p.Channels.Ntfy == nil && p.Channels.Email == nil {
		return fail("channels: at least one of telegram, ntfy and email")
	}
	tz, ok := getStr(raw, "time_zone")
	if !ok {
		tz = "UTC"
	}
	loc, err := checkTimeZone(tz, file+": time_zone")
	if err != nil {
		return nil, err
	}
	needs := func(what, ch string) error {
		if !p.Channels.Has(ch) {
			return fmt.Errorf("%s: %s: the preset has no channels.%s", file, what, ch)
		}
		return nil
	}

	p.People = newOrdered[*Person]()
	if people := getObj(raw, "people"); people != nil {
		for _, name := range people.Keys() {
			r := getObj(people, name)
			what := "people." + name
			person := &Person{Name: name}
			for _, ch := range channelNames {
				if r.Has(ch) {
					if err := needs(what+"."+ch, ch); err != nil {
						return nil, err
					}
				}
			}
			if v, ok := getNum(r, "telegram"); ok {
				id := int64(v)
				person.Telegram = &id
			}
			person.Ntfy, _ = getStr(r, "ntfy")
			person.Email, _ = getStr(r, "email")
			if q, _ := getStr(r, "quiet"); q != "" {
				qq, err := parseQuiet(q, file+": "+what+".quiet")
				if err != nil {
					return nil, err
				}
				person.Quiet = qq
			}
			p.People.Set(name, person)
		}
	}
	p.Groups = newOrdered[[]string]()
	if groups := getObj(raw, "groups"); groups != nil {
		for _, name := range groups.Keys() {
			v, _ := groups.Get(name)
			var members []string
			for _, m := range v.([]any) {
				s := m.(string)
				if !p.People.Has(s) {
					return fail("groups.%s: %s is not one of the people", name, jsString(s))
				}
				members = append(members, s)
			}
			p.Groups.Set(name, members)
		}
	}
	p.Rooms = newOrdered[*Room]()
	if rooms := getObj(raw, "rooms"); rooms != nil {
		for _, name := range rooms.Keys() {
			r := getObj(rooms, name)
			what := "rooms." + name
			room := &Room{Name: name}
			if t, ok := r.Get("telegram"); ok && truthy(t) {
				if err := needs(what+".telegram", "telegram"); err != nil {
					return nil, err
				}
				to := t.(*Obj)
				rt := &RoomTelegram{Topics: newOrdered[int64](), Names: map[string]string{}, MaxAutoTopics: 50}
				chat, _ := getNum(to, "chat")
				rt.Chat = int64(chat)
				if topics := getObj(to, "topics"); topics != nil {
					for _, tn := range topics.Keys() {
						n, why := topicName(tn)
						if why != "" {
							return fail("%s.telegram.topics: %s: %s", what, jsString(tn), why)
						}
						k := strings.ToLower(n)
						if rt.Topics.Has(k) {
							return fail("%s.telegram.topics: %s twice", what, n)
						}
						id, _ := getNum(topics, tn)
						rt.Topics.Set(k, int64(id))
						rt.Names[k] = n
					}
				}
				if v, ok := to.Get("auto_topics"); ok {
					rt.AutoTopics, _ = v.(bool)
				}
				if v, ok := getNum(to, "max_auto_topics"); ok {
					rt.MaxAutoTopics = int(v)
				}
				room.Telegram = rt
			}
			if v, ok := r.Get("ntfy"); ok {
				if err := needs(what+".ntfy", "ntfy"); err != nil {
					return nil, err
				}
				rn := &RoomNtfy{Topics: newOrdered[string]()}
				switch x := v.(type) {
				case string:
					rn.Topic = x
				case *Obj:
					rn.Topic, _ = getStr(x, "topic")
					if topics := getObj(x, "topics"); topics != nil {
						for _, tn := range topics.Keys() {
							n, why := topicName(tn)
							if why != "" {
								return fail("%s.ntfy.topics: %s: %s", what, jsString(tn), why)
							}
							nt, _ := getStr(topics, tn)
							rn.Topics.Set(strings.ToLower(n), nt)
						}
					}
				}
				room.Ntfy = rn
			}
			if r.Has("email") {
				if err := needs(what+".email", "email"); err != nil {
					return nil, err
				}
				room.Email, _ = getStr(r, "email")
			}
			if q, _ := getStr(r, "quiet"); q != "" {
				qq, err := parseQuiet(q, file+": "+what+".quiet")
				if err != nil {
					return nil, err
				}
				room.Quiet = qq
			}
			if room.Telegram == nil && room.Ntfy == nil && room.Email == "" {
				return fail("%s: a room needs a channel (telegram, ntfy or email)", what)
			}
			p.Rooms.Set(name, room)
		}
	}

	rl := getObj(raw, "limits")
	if rl == nil {
		rl = NewObj()
	}
	lim := defaultLimits
	if v, ok := getNum(rl, "title"); ok {
		lim.Title = int(v)
	}
	if t := getObj(rl, "text"); t != nil {
		if v, ok := getNum(t, "telegram"); ok {
			lim.Text.Telegram = int(v)
		}
		if v, ok := getNum(t, "ntfy"); ok {
			lim.Text.Ntfy = int(v)
		}
		if v, ok := getNum(t, "email"); ok {
			lim.Text.Email = int(v)
		}
	}
	if t := getObj(rl, "per_hour"); t != nil {
		if v, ok := getNum(t, "person"); ok {
			lim.PerHour.Person = int(v)
		}
		if v, ok := getNum(t, "room"); ok {
			lim.PerHour.Room = int(v)
		}
		if v, ok := getNum(t, "channel"); ok {
			lim.PerHour.Channel = int(v)
		}
	}
	for _, d := range []struct {
		key string
		to  *float64
	}{{"group_window", &lim.GroupWindow}, {"expires", &lim.Expires}, {"max_expires", &lim.MaxExpires}} {
		if v, ok := rl.Get(d.key); ok {
			s, err := seconds(v, file+": limits."+d.key)
			if err != nil {
				return nil, err
			}
			*d.to = s
		}
	}
	if v, ok := getNum(rl, "held"); ok {
		lim.Held = int(v)
	}
	if v, ok := rl.Get("image"); ok {
		b, err := bytesOf(v, file+": limits.image")
		if err != nil {
			return nil, err
		}
		lim.Image = b
	}
	if lim.Image < 1024 || lim.Image > maxImage {
		return fail("limits.image %s: from 1 KiB to 50 MB (Telegram's most for a file)", formatBytes(lim.Image))
	}
	if lim.Expires > lim.MaxExpires {
		return fail("limits.expires %s is over limits.max_expires %s", formatDuration(lim.Expires), formatDuration(lim.MaxExpires))
	}
	p.Limits = lim

	gu, _ := getStr(raw, "gosidian_url")
	if p.GosidianURL, err = httpURL(gu, file+": gosidian_url"); err != nil {
		return nil, err
	}
	name, _ := getStr(raw, "name")
	p.Name = name
	if d, ok := getStr(raw, "description"); ok {
		p.Description = d
	} else {
		p.Description = "Notifications to the people of the preset, and their answers (" + name + ")"
	}
	pub, ok := getStr(raw, "public_url")
	pubWhat := "NOTIFY_PUBLIC_URL"
	if ok {
		if pub != "" {
			pubWhat = file + ": public_url"
		}
	} else if e, ok := env("NOTIFY_PUBLIC_URL"); ok {
		pub = e
	}
	if p.PublicURL, err = httpURL(pub, pubWhat); err != nil {
		return nil, err
	}
	ga, _ := getStr(raw, "gosidian_api")
	if p.GosidianAPI, err = httpURL(ga, file+": gosidian_api"); err != nil {
		return nil, err
	}
	if p.GosidianAPI == "" {
		p.GosidianAPI = p.GosidianURL
	}
	p.TimeZone, p.Location = tz, loc
	store, ok := getStr(raw, "store_dir")
	if !ok {
		store = defaultStore
	}
	if len(store) > 1 {
		trimmed := strings.TrimRight(store, "/")
		if trimmed == "" {
			trimmed = "/"
		}
		store = trimmed
	}
	p.StoreDir = store
	p.Strings = map[string]string{}
	for _, kv := range defaultStrings {
		p.Strings[kv[0]] = kv[1]
	}
	if s := getObj(raw, "strings"); s != nil {
		for _, k := range s.Keys() {
			p.Strings[k], _ = getStr(s, k)
		}
	}
	return p, nil
}

// loadPreset reads the preset's file. A notify plugin without people has
// nothing to do: there is no default preset.
func loadPreset(file string, env envLookup) (*Preset, error) {
	b, err := os.ReadFile(file)
	if err != nil {
		code := errnoCode(err)
		if code == "" {
			return nil, err
		}
		var pe *os.PathError
		if errors.As(err, &pe) {
			return nil, fmt.Errorf("%s: %s, open '%s'", code, pe.Err.Error(), file)
		}
		return nil, err
	}
	return parsePreset(strings.ToValidUTF8(string(b), "\uFFFD"), file, env)
}

// hostOf is an http(s) address's host and port, as the manifest's network
// lists it.
func hostOf(addr string) string {
	u, err := parseURL(addr, nil)
	if err != nil {
		return addr
	}
	if u.port != "" {
		return u.hostPort()
	}
	if u.scheme == "https" {
		return u.host + ":443"
	}
	return u.host + ":80"
}

// hostsOfPreset are the hosts the plugin calls: the channels' servers and
// gosidian, to resume a run.
func hostsOfPreset(p *Preset) []string {
	var out []string
	add := func(h string) {
		for _, x := range out {
			if x == h {
				return
			}
		}
		out = append(out, h)
	}
	if p.Channels.Telegram != nil {
		add(hostOf(p.Channels.Telegram.APIURL))
	}
	if p.Channels.Ntfy != nil {
		add(hostOf(p.Channels.Ntfy.Server))
	}
	if p.Channels.Email != nil {
		add(p.Channels.Email.Host + ":" + strconv.Itoa(p.Channels.Email.Port))
	}
	if p.GosidianAPI != "" {
		add(hostOf(p.GosidianAPI))
	}
	if out == nil {
		out = []string{}
	}
	return out
}

// ordered is a map that keeps its keys' order, as a JavaScript object
// does (array indexes first).
type ordered[V any] struct {
	keys []string
	m    map[string]V
}

func newOrdered[V any]() *ordered[V] { return &ordered[V]{m: map[string]V{}} }

func (o *ordered[V]) Set(k string, v V) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

func (o *ordered[V]) Get(k string) (V, bool) {
	if o == nil {
		var zero V
		return zero, false
	}
	v, ok := o.m[k]
	return v, ok
}

func (o *ordered[V]) Has(k string) bool { _, ok := o.Get(k); return ok }

func (o *ordered[V]) Len() int {
	if o == nil {
		return 0
	}
	return len(o.keys)
}

// Keys are the keys in JavaScript's order.
func (o *ordered[V]) Keys() []string {
	if o == nil {
		return nil
	}
	x := &Obj{keys: o.keys}
	return x.Keys()
}
