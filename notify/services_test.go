package main

// The channels against real servers, when the tests are given them (as
// scripts/test.sh and the CI do, in containers): an ntfy server with
// access control (deny-all, a user and its token) and attachments, and a
// Mailpit SMTP that asks for a user and password. What arrives is read
// back from their APIs, an image's bytes too. Without NOTIFY_TEST_NTFY or
// NOTIFY_TEST_SMTP, skipped.

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	realNtfy      = os.Getenv("NOTIFY_TEST_NTFY")
	realNtfyToken = os.Getenv("NOTIFY_TEST_NTFY_TOKEN")
	realSMTP      = os.Getenv("NOTIFY_TEST_SMTP")
	realMailpit   = os.Getenv("NOTIFY_TEST_MAILPIT")
	realSMTPUser  = os.Getenv("NOTIFY_TEST_SMTP_USER")
	realSMTPPass  = os.Getenv("NOTIFY_TEST_SMTP_PASS")
)

func init() {
	remember(realNtfyToken)
	remember(realSMTPPass)
}

// real is the tests' preset with ntfy and email at the real servers; the
// topics are the run's own, under notify-*.
func real(t *testing.T, f *fakes, run string) *Preset {
	host, port, _ := strings.Cut(realSMTP, ":")
	if host == "" {
		host = "127.0.0.1"
	}
	if port == "" {
		port = itoa(f.smtp.Port)
	}
	server := realNtfy
	if server == "" {
		server = f.ntfy.URL
	}
	y := presetText(t, f, "")
	y = strings.Replace(y, `server: "`+f.ntfy.URL+`"`, `server: "`+server+`"`, 1)
	y = strings.Replace(y, fmt.Sprintf("host: 127.0.0.1, port: %d", f.smtp.Port), "host: "+host+", port: "+port, 1)
	y = strings.ReplaceAll(y, "alice-topic", "notify-"+run+"-alice")
	y = strings.ReplaceAll(y, "team-topic", "notify-"+run+"-team")
	return parse(t, y)
}

func runID() string {
	b := make([]byte, 3)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// fetchWith is a GET with ntfy's token, its status and body.
func fetchWith(t *testing.T, u string, token bool) (int, []byte) {
	t.Helper()
	req, err := http.NewRequest("GET", u, nil)
	must(t, err)
	if token {
		req.Header.Set("Authorization", "Bearer "+realNtfyToken)
	}
	res, err := http.DefaultClient.Do(req)
	must(t, err)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, b
}

func ntfyPoll(t *testing.T, topic string) []map[string]any {
	t.Helper()
	st, b := fetchWith(t, realNtfy+"/"+topic+"/json?poll=1", true)
	eq(t, st, 200)
	var out []map[string]any
	sc := bufio.NewScanner(strings.NewReader(string(b)))
	sc.Buffer(make([]byte, 1<<20), 1<<24)
	for sc.Scan() {
		if sc.Text() == "" {
			continue
		}
		var m map[string]any
		must(t, json.Unmarshal(sc.Bytes(), &m))
		if m["event"] == "message" {
			out = append(out, m)
		}
	}
	return out
}

func find(list []map[string]any, fn func(map[string]any) bool) map[string]any {
	for _, m := range list {
		if fn(m) {
			return m
		}
	}
	return nil
}

func actionsOf(m map[string]any) []string {
	var out []string
	for _, a := range J(m, "actions").([]any) {
		out = append(out, S(a, "action")+"|"+S(a, "label")+"|"+S(a, "url"))
	}
	return out
}

func pathOf(u string) string { x, _ := url.Parse(u); return x.Path }

func TestRealNtfy(t *testing.T) {
	if realNtfy == "" {
		t.Skip("no NOTIFY_TEST_NTFY")
	}
	f := newFakes(t)
	run := runID()
	sec := testSecrets
	sec.NtfyToken = realNtfyToken
	ta := startApp(t, real(t, f, run), appOpts{secrets: &sec})
	o := ok(t, ta, "send", map[string]any{"to": []any{"alice", "#team/agents"}, "title": "Il rilascio è pronto", "text": "v1.2.0: 3 correzioni\n<b>non è HTML</b>", "link": "https://example.com/release/1.2.0", "priority": "high", "channels": []any{"ntfy"}})
	eq(t, o.Counts, counts{Sent: 2})
	m := ntfyPoll(t, "notify-"+run+"-alice")[0]
	eq(t, m["title"], "Il rilascio è pronto")
	eq(t, m["message"], "v1.2.0: 3 correzioni\n<b>non è HTML</b>\n\nhttps://example.com/release/1.2.0")
	eq(t, m["priority"], 4)
	eq(t, m["click"], "https://example.com/release/1.2.0")
	eq(t, actionsOf(m), []string{"view|Open the link|https://example.com/release/1.2.0"})
	r := ntfyPoll(t, "notify-"+run+"-team")[0]
	eq(t, r["tags"], []string{"agents"})
	// Sends at once: the plugin posts them one at a time (ntfy 2.28
	// answers some concurrent posts of a token 403).
	burst := make([]int, 6)
	var wg sync.WaitGroup
	for i := range burst {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			burst[i] = structured(t, ta.call("send", map[string]any{"to": []any{"alice", "#team"}, "title": fmt.Sprintf("burst %d", i+1), "channels": []any{"ntfy"}})).Counts.Sent
		}(i)
	}
	wg.Wait()
	eq(t, burst, []int{2, 2, 2, 2, 2, 2})
	// A title alone is ntfy's message.
	n := 0
	for _, x := range ntfyPoll(t, "notify-"+run+"-alice") {
		if regexp.MustCompile(`^burst \d$`).MatchString(S(x, "message")) && x["title"] == nil {
			n++
		}
	}
	eq(t, n, 6)
	// A question: the action Answer opens the reply page; it decides with
	// a POST.
	ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Approvi il rilascio?", "choices": []any{"approva", "rifiuta"}, "resume_url": resumeURL(f.gs.URL), "channels": []any{"ntfy"}})
	q := find(ntfyPoll(t, "notify-"+run+"-alice"), func(x map[string]any) bool { return x["title"] == "Approvi il rilascio?" })
	var answer string
	for _, a := range J(q, "actions").([]any) {
		if S(a, "label") == "Answer" {
			answer = S(a, "url")
		}
	}
	eq(t, q["click"], answer)
	eq(t, q["priority"], 3)
	eq(t, get(t, ta.pageURL, pathOf(answer)).status, 200)
	eq(t, post(t, ta.pageURL, pathOf(answer), "choice=0").status, 200)
	until(t, "the resume", func() bool { return len(f.gs.Resumes()) == 1 })
	eq(t, f.gs.Resumes()[0].Body["choice"], "approva")

	// An image: an attachment, the message's fields in headers, UTF-8 and
	// a long text whole.
	long := strings.TrimSpace("Esito della prova: " + strings.Repeat("è passato; ", 260))
	img := ok(t, ta, "send", map[string]any{"to": []any{"alice", "#team/agents"}, "title": "L'anteprima è pronta 😀", "text": long, "link": "https://example.com/p/1/", "priority": "high", "image": f.gs.Ref("schermata della prova.png", png, nil), "channels": []any{"ntfy"}})
	eq(t, entryKeys(img.Sent, "status", "image"), []string{"sent/sent", "sent/sent"})
	a := find(ntfyPoll(t, "notify-"+run+"-alice"), func(x map[string]any) bool { return x["attachment"] != nil })
	eq(t, a["title"], "L'anteprima è pronta 😀")
	eq(t, a["message"], long+"\n\nhttps://example.com/p/1/")
	check(t, len(S(a, "message")) > 3000)
	eq(t, []any{a["priority"], a["click"]}, []any{4, "https://example.com/p/1/"})
	eq(t, actionsOf(a), []string{"view|Open the link|https://example.com/p/1/"})
	eq(t, []any{J(a, "attachment", "name"), J(a, "attachment", "type"), J(a, "attachment", "size")}, []any{"schermata-della-prova.png", "image/png", len(png)})
	st, got := fetchWith(t, S(a, "attachment", "url"), true)
	eq(t, st, 200)
	eq(t, sum(got), sum(png))
	team := find(ntfyPoll(t, "notify-"+run+"-team"), func(x map[string]any) bool { return x["attachment"] != nil })
	eq(t, team["tags"], []string{"agents"})
	// A question with an image: the action Answer, in a header, still
	// opens the page.
	ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Approvi la pagina?", "choices": []any{"approva", "rifai", "scarta"}, "resume_url": resumeURL(f.gs.URL), "channels": []any{"ntfy"}, "image": f.gs.Ref("s.png", png, nil)})
	iq := find(ntfyPoll(t, "notify-"+run+"-alice"), func(x map[string]any) bool { return x["title"] == "Approvi la pagina?" })
	var ia string
	for _, x := range J(iq, "actions").([]any) {
		if S(x, "label") == "Answer" {
			ia = S(x, "url")
		}
	}
	eq(t, iq["click"], ia)
	eq(t, J(iq, "attachment", "size"), len(png))
	eq(t, post(t, ta.pageURL, pathOf(ia), "choice=1").status, 200)
	until(t, "the second resume", func() bool { return len(f.gs.Resumes()) == 2 })
	eq(t, f.gs.Resumes()[1].Body["choice"], "rifai")
	ta.stop()

	// Without the token, the server's deny-all refuses: the error says so.
	none := testSecrets
	none.NtfyToken = ""
	u := startApp(t, real(t, f, run), appOpts{secrets: &none})
	match(t, refused(t, u, "send", map[string]any{"to": "alice", "title": "x", "channels": []any{"ntfy"}}), `^nothing went: alice/ntfy: ntfy answered 403: forbidden$`)
}

func mailpit(t *testing.T, path string, v any) {
	t.Helper()
	res, err := http.Get(realMailpit + path)
	must(t, err)
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if p, ok := v.(*[]byte); ok {
		*p = b
		return
	}
	must(t, json.Unmarshal(b, v))
}

// mailBy waits for the mail of a subject in Mailpit, and gives it whole.
func mailBy(t *testing.T, subject string) map[string]any {
	t.Helper()
	var id string
	end := time.Now().Add(10 * time.Second)
	for id == "" && time.Now().Before(end) {
		var list struct {
			Messages []struct{ ID, Subject string } `json:"messages"`
		}
		mailpit(t, "/api/v1/messages?limit=200", &list)
		for _, m := range list.Messages {
			if m.Subject == subject {
				id = m.ID
			}
		}
		if id == "" {
			time.Sleep(100 * time.Millisecond)
		}
	}
	if id == "" {
		t.Fatalf("timed out waiting for the mail %q in Mailpit", subject)
	}
	var full map[string]any
	mailpit(t, "/api/v1/message/"+id, &full)
	return full
}

func TestRealSMTP(t *testing.T) {
	if realSMTP == "" || realMailpit == "" {
		t.Skip("no NOTIFY_TEST_SMTP and NOTIFY_TEST_MAILPIT")
	}
	f := newFakes(t)
	run := runID()
	sec := testSecrets
	sec.SMTPUser, sec.SMTPPassword = realSMTPUser, realSMTPPass
	ta := startApp(t, real(t, f, run), appOpts{secrets: &sec})
	subject := "[high] Il rilascio è pronto " + run
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Il rilascio è pronto " + run, "text": "Righe in UTF-8: è, ü, 😀\n<a href=x>non è HTML</a>\n.una riga col punto", "link": "https://example.com/r/1", "priority": "high", "channels": []any{"email"}})
	full := mailBy(t, subject)
	eq(t, J(full, "From", "Address"), "notify@example.com")
	eq(t, J(full, "From", "Name"), "Notify")
	var tos []string
	for _, x := range J(full, "To").([]any) {
		tos = append(tos, S(x, "Address"))
	}
	eq(t, tos, []string{"alice@example.com"})
	eq(t, full["HTML"], "")
	eq(t, strings.ReplaceAll(S(full, "Text"), "\r\n", "\n"), "Righe in UTF-8: è, ü, 😀\n<a href=x>non è HTML</a>\n.una riga col punto\n\nhttps://example.com/r/1\n")
	var h map[string][]string
	mailpit(t, "/api/v1/message/"+S(full, "ID")+"/headers", &h)
	match(t, h["Content-Type"][0], `^text/plain; charset=utf-8`)
	eq(t, h["X-Priority"][0], "1 (Highest)")
	eq(t, h["Auto-Submitted"][0], "auto-generated")
	// A question by email: the link, a GET that decides nothing, the POST.
	ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Approvi? " + run, "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL), "channels": []any{"email"}})
	text := strings.ReplaceAll(S(mailBy(t, "Approvi? "+run), "Text"), "\r\n", "\n")
	match(t, text, `^sì / no\n\nAnswer: http://127\.0\.0\.1:\d+/r/[A-Za-z0-9_-]{22}\n$`)
	link := regexp.MustCompile(`Answer: (\S+)`).FindStringSubmatch(text)[1]
	eq(t, get(t, ta.pageURL, pathOf(link)).status, 200)
	eq(t, len(f.gs.Resumes()), 0)
	eq(t, post(t, ta.pageURL, pathOf(link), "choice=1").status, 200)
	until(t, "the resume", func() bool { return len(f.gs.Resumes()) == 1 })
	r := f.gs.Resumes()[0].Body
	eq(t, []any{r["choice"], r["by"], r["channel"]}, []string{"no", "alice", "page"})

	// An image: an attachment beside the text, which stays text/plain.
	ok(t, ta, "send", map[string]any{"to": "alice", "title": "Con immagine " + run, "text": "Il testo resta testo.\n<b>non è HTML</b>", "image": f.gs.Ref("schermata della prova.png", png, nil), "channels": []any{"email"}})
	wi := mailBy(t, "Con immagine "+run)
	eq(t, strings.ReplaceAll(S(wi, "Text"), "\r\n", "\n"), "Il testo resta testo.\n<b>non è HTML</b>\n")
	eq(t, wi["HTML"], "")
	atts := J(wi, "Attachments").([]any)
	eq(t, len(atts), 1)
	eq(t, []any{J(atts[0], "FileName"), J(atts[0], "ContentType"), J(atts[0], "Size")}, []any{"schermata-della-prova.png", "image/png", len(png)})
	var part []byte
	mailpit(t, "/api/v1/message/"+S(wi, "ID")+"/part/"+S(atts[0], "PartID"), &part)
	eq(t, sum(part), sum(png))
	ta.stop()

	// A wrong password: the server's refusal, and no password in it.
	wrong := sec
	wrong.SMTPPassword = "wrong-password-0"
	u := startApp(t, real(t, f, run), appOpts{secrets: &wrong})
	e := refused(t, u, "send", map[string]any{"to": "alice", "title": "x", "channels": []any{"email"}})
	match(t, e, `^nothing went: alice/email: email: EAUTH 535`)
	check(t, !strings.Contains(e, "wrong-password-0") && !strings.Contains(e, realSMTPPass))
}
