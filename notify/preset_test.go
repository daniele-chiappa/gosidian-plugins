package main

// The preset: its defaults, every field, the destinations it allows, the
// channels its people and rooms need, the secrets in files, and what it
// refuses; the plain text, the cuts, the quiet hours in a time zone.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const minPreset = `name: n
channels: {ntfy: {server: "https://ntfy.example.com"}}
people: {alice: {ntfy: alice-1}}
`

func TestDefaults(t *testing.T) {
	p := parse(t, minPreset)
	eq(t, p.PublicURL, "")
	eq(t, p.GosidianURL, "")
	eq(t, p.GosidianAPI, "")
	eq(t, p.TimeZone, "UTC")
	eq(t, p.StoreDir, "/var/lib/gosidian-notify")
	eq(t, p.Limits, defaultLimits)
	eq(t, p.Limits.PerHour, PerHour{Person: 30, Room: 60, Channel: 300})
	eq(t, p.Limits.GroupWindow, 600.0)
	for _, kv := range defaultStrings {
		eq(t, p.S(kv[0]), kv[1])
	}
	eq(t, len(p.Strings), len(defaultStrings))
	check(t, p.Channels.Telegram == nil && p.Channels.Email == nil)
	eq(t, *p.Channels.Ntfy, NtfyConfig{Server: "https://ntfy.example.com"})
	alice, _ := p.People.Get("alice")
	eq(t, *alice, Person{Name: "alice", Ntfy: "alice-1"})
	eq(t, hostsOfPreset(p), []string{"ntfy.example.com:443"})
}

func TestEveryField(t *testing.T) {
	p, err := parsePreset(`
name: avvisi
description: Gli avvisi
public_url: https://notify.example.com/base/
gosidian_url: https://gosidian.example.com
gosidian_api: http://gosidian:8080
time_zone: Europe/Rome
store_dir: /data/notify/
channels:
  telegram: {token_file: /run/secrets/tg, poll: false, poll_timeout: 30}
  ntfy: {server: "http://ntfy.example.com:8090/", token_file: /run/secrets/ntfy}
  email: {host: smtp.example.com, user_file: /run/secrets/u, password_file: /run/secrets/p, from: "Notify <notify@example.com>"}
people:
  alice: {telegram: 111, ntfy: alice-topic, email: alice@example.com, quiet: "22:30-7:00"}
  bob: {email: bob@example.com}
groups: {ops: [alice, bob]}
rooms:
  team:
    telegram: {chat: -1001234567890, topics: {Agents: 15, "release notes": 12}, auto_topics: true, max_auto_topics: 9}
    ntfy: {topic: team, topics: {errors: team-errors}}
    email: team@example.com
    quiet: "23:00-06:00"
limits:
  title: 120
  text: {telegram: 3000, ntfy: 2000, email: 9000}
  per_hour: {person: 5, room: 6, channel: 7}
  group_window: 5m
  expires: 2h
  max_expires: 2d
  held: 20
  image: 4MiB
strings: {lang: it, answer: Rispondi, digest: "{count} avvisi durante il silenzio"}
`, "p", envOf(map[string]string{"NOTIFY_PUBLIC_URL": "http://ignored"}))
	must(t, err)
	eq(t, p.PublicURL, "https://notify.example.com/base")
	eq(t, p.GosidianAPI, "http://gosidian:8080")
	eq(t, p.StoreDir, "/data/notify")
	eq(t, *p.Channels.Telegram, TelegramConfig{TokenFile: "/run/secrets/tg", APIURL: "https://api.telegram.org", Poll: false, PollTimeout: 30})
	eq(t, *p.Channels.Email, EmailConfig{Host: "smtp.example.com", Port: 587, Security: "starttls", UserFile: "/run/secrets/u", PasswordFile: "/run/secrets/p", From: "Notify <notify@example.com>"})
	alice, _ := p.People.Get("alice")
	eq(t, *alice.Quiet, Quiet{From: 22*60 + 30, To: 7 * 60, Text: "22:30-07:00"})
	ops, _ := p.Groups.Get("ops")
	eq(t, ops, []string{"alice", "bob"})
	team, _ := p.Rooms.Get("team")
	tt := team.Telegram
	eq(t, []any{tt.Chat, tt.Topics.Keys(), tt.Topics.m, tt.Names, tt.AutoTopics, tt.MaxAutoTopics},
		[]any{-1001234567890, []string{"agents", "release notes"}, map[string]int64{"agents": 15, "release notes": 12}, map[string]string{"agents": "Agents", "release notes": "release notes"}, true, 9})
	eq(t, []any{team.Ntfy.Topic, team.Ntfy.Topics.m}, []any{"team", map[string]string{"errors": "team-errors"}})
	eq(t, p.Limits, Limits{Title: 120, Text: TextLimits{Telegram: 3000, Ntfy: 2000, Email: 9000}, PerHour: PerHour{Person: 5, Room: 6, Channel: 7},
		GroupWindow: 300, Expires: 7200, MaxExpires: 172800, Held: 20, Image: 4 * (1 << 20)})
	eq(t, p.S("answer"), "Rispondi")
	eq(t, p.S("recorded"), "Recorded: {choice}. Thank you.")
	eq(t, hostsOfPreset(p), []string{"api.telegram.org:443", "ntfy.example.com:8090", "smtp.example.com:587", "gosidian:8080"})
	q, err := parsePreset(minPreset, "p", envOf(map[string]string{"NOTIFY_PUBLIC_URL": "http://notify.lan:8086/"}))
	must(t, err)
	eq(t, q.PublicURL, "http://notify.lan:8086")
	// TLS from the start on 465, unless the preset says otherwise.
	tls := strings.Replace(strings.Replace(minPreset, `ntfy: {server: "https://ntfy.example.com"}`, "email: {host: smtp.example.com, port: 465, from: a@example.com}", 1), "ntfy: alice-1", "email: a@example.com", 1)
	eq(t, parse(t, tls).Channels.Email.Security, "tls")
}

func TestWhatAPresetMayNotBe(t *testing.T) {
	bad := func(y, why string) {
		t.Helper()
		_, err := parsePreset(y, "p", noEnv)
		if err == nil {
			t.Fatalf("taken: %s", y)
		}
		match(t, err.Error(), why)
	}
	rep := func(old, new string) string { return strings.Replace(minPreset, old, new, 1) }
	bad("people: {}\n", `must have required property 'name'`)
	bad("name: x\n", `at least one of telegram, ntfy and email`)
	bad(minPreset+"extra: 1\n", `must NOT have additional properties`)
	bad(rep("alice: {ntfy: alice-1}", "alice: {telegram: 1}"), `people.alice.telegram: the preset has no channels.telegram`)
	bad(rep("alice: {ntfy: alice-1}", "Alice: {ntfy: a}"), `must match pattern`)
	bad(rep("alice: {ntfy: alice-1}", "alice: {ntfy: 'has space'}"), `must match pattern`)
	bad(rep("alice: {ntfy: alice-1}", "alice: {ntfy: a, quiet: '25:00-07:00'}"), `is not hours like 22:00-07:00`)
	bad(rep("alice: {ntfy: alice-1}", "alice: {ntfy: a, quiet: '07:00-07:00'}"), `starts and ends at the same time`)
	bad(minPreset+"groups: {ops: [alice, zed]}\n", `groups.ops: "zed" is not one of the people`)
	bad(minPreset+"rooms: {team: {}}\n", `a room needs a channel`)
	bad(minPreset+"rooms: {team: {telegram: {chat: -1}}}\n", `rooms.team.telegram: the preset has no channels.telegram`)
	bad(minPreset+"rooms: {team: {ntfy: {topic: t, topics: {\"a/b\": x}}}}\n", `a topic's name holds no / or #`)
	bad(minPreset+"time_zone: Mars/Olympus\n", `is not a time zone`)
	bad(minPreset+"limits: {expires: 9d}\n", `limits.expires 9d is over limits.max_expires 7d`)
	bad(minPreset+"public_url: \"http://x/?a=1\"\n", `a query`)
	bad(minPreset+"gosidian_url: \"ftp://x\"\n", `not http\(s\)`)
	bad(rep(`server: "https://ntfy.example.com"`, `server: "https://u:p@ntfy.example.com"`), `credentials`)
	bad(rep("alice: {ntfy: alice-1}", `alice: {ntfy: a, email: 'x@example.com\nBcc: y@example.com'}`), `people\.alice\.email|must match pattern`)
	bad(rep(`ntfy: {server: "https://ntfy.example.com"}`, `ntfy: {server: "https://ntfy.example.com"}, email: {host: h, from: a@example.com, user_file: /u}`), `user_file and password_file go together`)
	bad(minPreset+"strings: {recorded: \"a\\nb\"}\n", `must match pattern`)
}

func TestTheExamplePresetIsValid(t *testing.T) {
	b, err := os.ReadFile("presets/notify.yaml")
	must(t, err)
	p, err := parsePreset(string(b), "presets/notify.yaml", noEnv)
	must(t, err)
	eq(t, p.Name, "notify")
	eq(t, p.TimeZone, "Europe/Rome")
	team, _ := p.Rooms.Get("team")
	check(t, team.Telegram != nil && team.Telegram.AutoTopics)
	eq(t, p.Limits, defaultLimits)
}

func TestSecrets(t *testing.T) {
	dir := t.TempDir()
	f := func(n, v string) string {
		p := filepath.Join(dir, n)
		must(t, os.WriteFile(p, []byte(v), 0o600))
		return p
	}
	tg := f("tg", "987654:AAEsecretpartofthetoken-xyz123\n")
	nt := f("ntfy", "tk_anothersecret0123456789\n")
	u := f("u", "mailer\n")
	pw := f("p", "hunter2-smtp-pass\n")
	p := parse(t, `name: x
channels:
  telegram: {token_file: `+tg+`}
  ntfy: {server: "https://ntfy.example.com", token_file: `+nt+`}
  email: {host: smtp.example.com, user_file: `+u+`, password_file: `+pw+`, from: a@example.com}
people: {alice: {telegram: 1}}
`)
	s, err := loadSecrets(p)
	must(t, err)
	eq(t, s, Secrets{TelegramToken: "987654:AAEsecretpartofthetoken-xyz123", NtfyToken: "tk_anothersecret0123456789", SMTPUser: "mailer", SMTPPassword: "hunter2-smtp-pass"})
	eq(t, redact("a 987654:AAEsecretpartofthetoken-xyz123 b tk_anothersecret0123456789 c hunter2-smtp-pass d mailer"), "a [secret] b [secret] c [secret] d mailer")
	eq(t, redact("POST https://x/bot123:ABCdef_-ghi/sendMessage"), "POST https://x/bot[secret]/sendMessage")
	eq(t, redact("http://g/api/v1/runs/r1/resume?key=abcdef0123&step=w"), "http://g/api/v1/runs/r1/resume?key=[secret]&step=w")
	must(t, os.WriteFile(tg, nil, 0o600))
	_, err = loadSecrets(p)
	match(t, err.Error(), `channels.telegram.token_file: .* is empty`)
	must(t, os.WriteFile(tg, []byte("not a token"), 0o600))
	_, err = loadSecrets(p)
	match(t, err.Error(), `does not hold a bot's token`)
	must(t, os.Remove(tg))
	_, err = loadSecrets(p)
	match(t, err.Error(), `cannot be read \(ENOENT\)`)
}

func TestPlainText(t *testing.T) {
	ch := func(r ...rune) string { return string(r) }
	eq(t, clean("a"+ch(0x202e)+"b"+ch(0x2066)+"c"+ch(0x200f)+"d"+ch(0)+"e"+ch(0x1b)+"f"+ch(0x7f)+"g"+ch(0x85)+"h"+ch(0x2028)+"i", false), "abcdefghi")
	eq(t, clean("  uno\r\ndue\rtre\n\n\n\nquattro\t \n", true), "uno\ndue\ntre\n\nquattro")
	eq(t, clean("titolo\nsu\tdue  righe", false), "titolo su due righe")
	eq(t, clean("<b>bold</b> *md* [x](javascript:alert(1))", true), "<b>bold</b> *md* [x](javascript:alert(1))", "HTML and markdown stay text")
	eq(t, capUnits("abcdef", 6), "abcdef")
	eq(t, capUnits("abcdefg", 6), "abcde…")
	// A pair is never cut in half.
	eq(t, capUnits("abcd😀xyz", 6), "abcd…")
	eq(t, capBytes("àààà", 8), "àààà")
	eq(t, capBytes("àààà", 7), "àà…")
	check(t, len(capBytes(strings.Repeat("é", 5000), 4096)) <= 4096)
	n, why := topicName("  release   notes ")
	eq(t, []string{n, why}, []string{"release notes", ""})
	_, why = topicName("a/b")
	check(t, why != "")
	_, why = topicName(strings.Repeat("x", 129))
	check(t, why != "")
	_, why = topicName(ch(0x202e))
	check(t, why != "")
	eq(t, linkError("https://example.com/a?b=1"), "")
	match(t, linkError("javascript:alert(1)"), `not http\(s\)`)
	match(t, linkError("https://u:p@example.com/"), `no credentials`)
	match(t, linkError("nope"), `not an address`)
}

func TestQuietHoursInTheTimeZone(t *testing.T) {
	q, err := parseQuiet("22:00-07:00", "q")
	must(t, err)
	rome := func(s string) int64 {
		x, _ := time.Parse(time.RFC3339, "2026-10-20T"+s+":00+02:00")
		return x.UnixMilli()
	}
	utc := func(s string) int64 { x, _ := time.Parse(time.RFC3339, s); return x.UnixMilli() }
	romeLoc, _ := loadTimeZone("Europe/Rome")
	utcLoc, _ := loadTimeZone("UTC")
	eq(t, minuteOf(rome("22:15"), romeLoc), 22*60+15)
	eq(t, minuteOf(rome("22:15"), utcLoc), 20*60+15)
	eq(t, inQuiet(q, rome("21:59"), romeLoc), false)
	eq(t, inQuiet(q, rome("22:00"), romeLoc), true)
	eq(t, inQuiet(q, rome("03:00"), romeLoc), true)
	eq(t, inQuiet(q, rome("07:00"), romeLoc), false)
	// In UTC, the same instants are two hours earlier.
	eq(t, inQuiet(q, rome("23:30"), utcLoc), false)
	eq(t, inQuiet(q, rome("00:30"), utcLoc), true)
	day, _ := parseQuiet("12:00-14:00", "q")
	eq(t, inQuiet(day, rome("13:00"), romeLoc), true)
	eq(t, inQuiet(day, rome("14:00"), romeLoc), false)
	// After the change to winter time (25 October): 22:30 is UTC+1.
	eq(t, inQuiet(q, utc("2026-10-26T21:30:00Z"), romeLoc), true)
	eq(t, inQuiet(q, utc("2026-10-26T20:30:00Z"), romeLoc), false)
}

// TestDuplicateKeys: a key twice in a map is refused, as the yaml package
// of JavaScript (which the plugin used before) words it; the expected texts
// are what it said.
func TestDuplicateKeys(t *testing.T) {
	for _, c := range [][2]string{
		{"a: 1\nb: 2\na: 3\n", "Map keys must be unique at line 3, column 1:\n\nb: 2\na: 3\n^\n"},
		{"x: {a: 1, a: 2}\n", "Map keys must be unique at line 1, column 11:\n\nx: {a: 1, a: 2}\n          ^\n"},
		{"x:\n  a: 1\n  b: {c: 1}\n  a: 2\n", "Map keys must be unique at line 4, column 3:\n\n  b: {c: 1}\n  a: 2\n  ^\n"},
		{"1: a\n'1': b\n", ""},
		{"1: a\n1.0: b\n", "Map keys must be unique at line 2, column 1:\n\n1: a\n1.0: b\n^\n"},
		{"~: a\nnull: b\n", "Map keys must be unique at line 2, column 1:\n\n~: a\nnull: b\n^\n"},
		{"a: 1\n\"a\": 2\n", "Map keys must be unique at line 2, column 1:\n\na: 1\n\"a\": 2\n^\n"},
		{"x:\n  - {k: 1, k: 2}\n", "Map keys must be unique at line 2, column 12:\n\n  - {k: 1, k: 2}\n           ^\n"},
		{"a: {b: 1, b: 2}\na: 3\n", "Map keys must be unique at line 1, column 11:\n\na: {b: 1, b: 2}\n          ^\n"},
		{"long: " + strings.Repeat("y", 100) + "\nlong: 2\n", "Map keys must be unique at line 2, column 1:\n\nlong: " + strings.Repeat("y", 73) + "…\nlong: 2\n^\n"},
		{"x: {" + strings.Repeat("k", 70) + ": 1, " + strings.Repeat("k", 70) + ": 2}\n", "Map keys must be unique at line 1, column 80:\n\n…" + strings.Repeat("k", 34) + ": 1, " + strings.Repeat("k", 39) + "…\n" + strings.Repeat(" ", 40) + "^\n"},
		{"? a\n: 1\n? a\n: 2\n", "Map keys must be unique at line 3, column 3:\n\n? a\n  ^\n"},
		{"a: 1\n# c\na: 2\n", "Map keys must be unique at line 3, column 1:\n\n# c\na: 2\n^\n"},
		{"a: 1\n\na: 2\n", "Map keys must be unique at line 3, column 1:\n\n\na: 2\n^\n"},
		{"é: 1\nb: {é: 1, é: 2}\n", "Map keys must be unique at line 2, column 11:\n\nb: {é: 1, é: 2}\n          ^\n"},
		{"a: 1\r\na: 2\r\n", "Map keys must be unique at line 2, column 1:\n\na: 1\r\na: 2\n^\n"},
		{"&k a: 1\n*k : 2\n", ""},
	} {
		_, err := parseYAML(c[0])
		got := ""
		if err != nil {
			got = err.Error()
		}
		eq(t, got, c[1], c[0])
	}
	// The preset says the same.
	_, err := parsePreset(minPreset+"name: again\n", "p", noEnv)
	eq(t, err.Error(), "Map keys must be unique at line 4, column 1:\n\npeople: {alice: {ntfy: alice-1}}\nname: again\n^\n")
}
