// The harness of separation-test.sh: a fake Telegram Bot API (8081), a
// fake gosidian (8082: its resume address, and its file tickets for the
// images) and a host outside the preset (8083) that counts every request it
// gets; calls of send, ask and cancel through MCP to the plugin as it runs
// in production, beside a real ntfy (without attachments) and a real
// Mailpit; the answers from the reply page and from Telegram's buttons. It
// checks that the destinations come only from the preset, that the plugin
// calls no host but the preset's (the links it is given, the resume_url of
// another host, an image's url of another host), that an image goes as a
// photo, an attachment by email, without it on an ntfy that takes none,
// that a GET decides nothing and a press of someone not allowed counts for
// nothing, and that no secret is in any output. It writes the reply page's
// tokens and the file tickets it saw to /out/tokens, for the script to look
// for in the logs and the state; it exits non-zero if something failed.
//
// Run by separation-test.sh with go run, in the Go image of the plugin's
// build stage, on the test's network.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/daniele-chiappa/gosidian-plugins/notify/internal/fake"
	"github.com/mark3labs/mcp-go/client"
	"github.com/mark3labs/mcp-go/client/transport"
	"github.com/mark3labs/mcp-go/mcp"
)

const (
	pluginToken = "t0k-separation"
	run         = "sep-1"
)

var (
	failed  []string
	outputs []string
)

func env(k string) string {
	v := os.Getenv(k)
	if v == "" {
		fmt.Fprintf(os.Stderr, "%s is not set\n", k)
		os.Exit(2)
	}
	return v
}

func jsonOf(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func expect(what string, ok bool, got any) {
	if ok {
		fmt.Printf("ok   %s\n", what)
		return
	}
	g := jsonOf(got)
	if len(g) > 400 {
		g = g[:400]
	}
	fmt.Printf("FAIL %s: %s\n", what, g)
	failed = append(failed, what)
}

// until waits for a condition, at most d; it says nothing when it times
// out: the checks after say what failed.
func until(d time.Duration, fn func() bool) {
	end := time.Now().Add(d)
	for time.Now().Before(end) {
		if fn() {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// J reads into a decoded JSON value: J(v, "a", 0, "b").
func J(v any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := v.(map[string]any)
			v = m[k]
		case int:
			a, _ := v.([]any)
			if k < 0 {
				k += len(a)
			}
			if k < 0 || k >= len(a) {
				return nil
			}
			v = a[k]
		}
	}
	return v
}

func S(v any, path ...any) string { s, _ := J(v, path...).(string); return s }

func N(v any, path ...any) float64 { f, _ := J(v, path...).(float64); return f }

// result is a node's result, as gosidian reads it.
type result struct {
	IsError bool
	Text    string
	Out     map[string]any
}

func decode(r *mcp.CallToolResult) result {
	out := result{IsError: r.IsError}
	if len(r.Content) > 0 {
		if tc, ok := r.Content[0].(mcp.TextContent); ok {
			out.Text = tc.Text
		}
	}
	_ = json.Unmarshal([]byte(jsonOf(r.StructuredContent)), &out.Out)
	return out
}

type response struct {
	status  int
	headers http.Header
	text    string
}

// fetch is a request; one that fails is a status 0, and the checks after
// say what failed.
func fetch(method, url, body string, headers map[string]string) response {
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rd)
	if err != nil {
		return response{text: err.Error(), headers: http.Header{}}
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return response{text: err.Error(), headers: http.Header{}}
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return response{status: res.StatusCode, headers: res.Header, text: string(b)}
}

func fetchJSON(url string, headers map[string]string) any {
	var v any
	_ = json.Unmarshal([]byte(fetch("GET", url, "", headers).text), &v)
	return v
}

func main() {
	bot := env("SEP_BOT")
	ntfyToken := env("SEP_NTFY_TOKEN")
	smtpPass := env("SEP_SMTP_PASS")
	key := env("SEP_KEY")

	tg, err := fake.NewTelegram(bot, &fake.Listen{Host: "0.0.0.0", Port: 8081, Name: "harness"})
	if err != nil {
		panic(err)
	}
	gs, err := fake.NewGosidian(&fake.Listen{Host: "0.0.0.0", Port: 8082, Name: "harness"})
	if err != nil {
		panic(err)
	}
	var outsideMu sync.Mutex
	var outside []string
	ln, err := net.Listen("tcp", "0.0.0.0:8083")
	if err != nil {
		panic(err)
	}
	go func() {
		_ = http.Serve(ln, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			outsideMu.Lock()
			outside = append(outside, r.Method+" "+r.URL.String())
			outsideMu.Unlock()
			_, _ = io.WriteString(w, "outside")
		}))
	}()

	until(60*time.Second, func() bool { return fetch("GET", "http://notify:8000/health", "", nil).status == 200 })
	ctx := context.Background()
	c, err := client.NewStreamableHttpClient("http://notify:8000/mcp", transport.WithHTTPHeaders(map[string]string{"Authorization": "Bearer " + pluginToken}))
	if err != nil {
		panic(err)
	}
	if err := c.Start(ctx); err != nil {
		panic(err)
	}
	if _, err := c.Initialize(ctx, mcp.InitializeRequest{Params: mcp.InitializeParams{ProtocolVersion: mcp.LATEST_PROTOCOL_VERSION,
		ClientInfo: mcp.Implementation{Name: "separation-test", Version: "0"}}}); err != nil {
		panic(err)
	}
	call := func(name string, args map[string]any, project ...string) result {
		pr := "sep"
		if len(project) > 0 {
			pr = project[0]
		}
		req := mcp.CallToolRequest{}
		req.Params.Name = name
		req.Params.Arguments = args
		req.Params.Meta = &mcp.Meta{AdditionalFields: map[string]any{"gosidian/project": pr, "gosidian/run": run}}
		cx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		r, err := c.CallTool(cx, req)
		if err != nil {
			outputs = append(outputs, err.Error())
			return result{IsError: true, Text: err.Error()}
		}
		outputs = append(outputs, jsonOf(r))
		return decode(r)
	}
	resume := "http://harness:8082/api/v1/runs/" + run + "/resume?key=" + key

	// 1. The manifest: the preset's hosts only (gosidian's among them, for
	// the files too), the files a pipeline hands it, no secret.
	mr, err := c.CallTool(ctx, mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "gosidian_manifest", Arguments: map[string]any{}}})
	if err != nil {
		panic(err)
	}
	man := decode(mr).Out
	outputs = append(outputs, jsonOf(man))
	expect("the manifest reads files; its network is the preset's channels and gosidian",
		jsonOf(man["permissions"]) == `{"files":true,"network":["harness:8081","ntfy:80","mailpit:1025","harness:8082"]}`, man["permissions"])
	var nodes []any
	for _, n := range J(man, "nodes").([]any) {
		nodes = append(nodes, []any{J(n, "name"), J(n, "files"), J(n, "file_refs")})
	}
	expect("send and ask take an image by reference", jsonOf(nodes) == `[["send",["image"],true],["ask",["image"],true],["cancel",null,null]]`, nodes)

	// 2. Destinations only from the preset; no address, no link out.
	for _, x := range []struct{ to, why string }{
		{"alice@example.com", `is not a person`},
		{"-1001234567890", `is not a person`},
		{"http://harness:8083/hook", `is not a person`},
		{"@nobody", `no group nobody`},
		{"#team/unknown", `the room team has no topic unknown`},
	} {
		r := call("send", map[string]any{"to": x.to, "title": "x"})
		expect("to "+x.to+" refused", r.IsError && regexp.MustCompile(x.why).MatchString(r.Text), r.Text)
	}
	cred := call("send", map[string]any{"to": "alice", "title": "x", "link": "http://user:pw@harness:8083/"})
	expect("a link with credentials refused", cred.IsError && strings.Contains(cred.Text, "no credentials"), cred.Text)
	away := call("ask", map[string]any{"to": "alice", "title": "x", "choices": []any{"a", "b"}, "resume_url": "http://harness:8083/api/v1/runs/" + run + "/resume?key=" + key})
	expect("a resume_url of another host refused", away.IsError && strings.Contains(away.Text, "not an address of gosidian's"), away.Text)
	// An image's url names gosidian only: one of another host is not
	// fetched.
	var tickets []string
	handed := func(name string, data []byte) map[string]any {
		r := gs.Ref(name, data, nil)
		tickets = append(tickets, fake.TicketOf(r))
		return r
	}
	elsewhere := handed("shot.png", fake.PNG)
	elsewhere["url"] = strings.Replace(elsewhere["url"].(string), "harness:8082", "harness:8083", 1)
	far := call("send", map[string]any{"to": "alice", "title": "x", "image": elsewhere})
	expect("an image's url of another host refused", far.IsError && strings.Contains(far.Text, "not an address of gosidian's"), far.Text)
	svg := call("send", map[string]any{"to": "alice", "title": "x", "image": handed("logo.png", []byte("<svg xmlns='http://www.w3.org/2000/svg'/>"))})
	expect("a file that is not an image refused, by its bytes", svg.IsError && strings.Contains(svg.Text, "not a PNG, JPEG, WebP or GIF image"), svg.Text)

	// 3. A notice to a person and a room's topic, with a link the plugin
	// must not open.
	until(90*time.Second, func() bool { return len(tg.Of("getUpdates")) > 0 })
	sent := call("send", map[string]any{"to": []any{"alice", "#team/agents"}, "title": "Run failed", "text": "<b>step 3</b> of pipelines/import", "link": "http://harness:8083/should-not-be-fetched", "priority": "high"})
	fmt.Printf("--- send: %s\n", sent.Text)
	expect("send: 5 sent (alice's three channels, the room's two)", N(sent.Out, "counts", "sent") == 5, sent.Out)
	var msgs []map[string]any
	var where []string
	for _, x := range tg.Of("sendMessage") {
		msgs = append(msgs, x.Body)
		where = append(where, jsonOf([]any{x.Body["chat_id"], J(x.Body, "message_thread_id")}))
	}
	sort.Strings(where)
	expect("Telegram: the person's chat and the room's topic", strings.Join(where, ",") == "[-1001234567890,15],[111111111,null]", msgs)
	plain := len(msgs) > 0
	for _, m := range msgs {
		plain = plain && m["parse_mode"] == nil && strings.Contains(S(m, "text"), "<b>step 3</b>")
	}
	expect("Telegram: no parse_mode", plain, msgs)
	ntfy := func(topic string) []map[string]any {
		r := fetch("GET", "http://ntfy/"+topic+"/json?poll=1", "", map[string]string{"Authorization": "Bearer " + ntfyToken})
		var out []map[string]any
		for _, l := range strings.Split(r.text, "\n") {
			var m map[string]any
			if json.Unmarshal([]byte(l), &m) == nil && m["event"] == "message" {
				out = append(out, m)
			}
		}
		return out
	}
	na := ntfy("notify-sep-alice")
	expect("ntfy: alice's message, priority high", len(na) == 1 && N(na[0], "priority") == 4 && na[0]["title"] == "Run failed", na)
	mails := func() []any {
		l, _ := J(fetchJSON("http://mailpit:8025/api/v1/messages?limit=100", nil), "messages").([]any)
		return l
	}
	mailBy := func(fn func(any) bool) any {
		var found any
		until(20*time.Second, func() bool {
			for _, m := range mails() {
				if fn(m) {
					found = m
					return true
				}
			}
			return false
		})
		return found
	}
	m1 := mailBy(func(m any) bool { return S(m, "Subject") == "[high] Run failed" })
	expect("email: alice's, plain text", m1 != nil, mails())

	// 3b. An image: a photo on Telegram, an attachment by email; this ntfy
	// takes no attachments: its message without it, said.
	shot := handed("preview check.png", fake.PNG)
	pic := call("send", map[string]any{"to": []any{"alice", "#team/agents"}, "title": "Preview ready", "text": "7 steps of 7", "image": shot})
	fmt.Printf("--- send with an image: %s\n", pic.Text)
	ent, _ := J(pic.Out, "sent").([]any)
	n := 0
	for _, t := range gs.Fetched() {
		if t == fake.TicketOf(shot) {
			n++
		}
	}
	expect("the image fetched once, from gosidian", n == 1, gs.Fetched())
	expect("send with an image: 5 sent", N(pic.Out, "counts", "sent") == 5, pic.Out)
	others, othersSent, ntfyDropped, ntfyN := 0, true, true, 0
	for _, e := range ent {
		if S(e, "channel") == "ntfy" {
			ntfyN++
			ntfyDropped = ntfyDropped && S(e, "image") == "dropped" && strings.Contains(S(e, "note"), "takes no attachments")
		} else {
			others++
			othersSent = othersSent && S(e, "image") == "sent"
		}
	}
	expect("Telegram and email: the image sent", othersSent && others == 3, ent)
	expect("ntfy without attachments: the message without the image, said", ntfyDropped && ntfyN == 2, ent)
	photos := tg.Of("sendPhoto")
	good := len(photos) == 2
	var pb []any
	for _, p := range photos {
		pb = append(pb, p.Body)
		good = good && p.File != nil && fake.SHA256(p.File.Data) == fake.SHA256(fake.PNG) && p.Body["caption"] == "Preview ready\n\n7 steps of 7"
	}
	expect("Telegram: photos uploaded, the bytes the image's, the text the caption", good, pb)
	mi := mailBy(func(m any) bool { return S(m, "Subject") == "Preview ready" })
	var mfull any
	if mi != nil {
		mfull = fetchJSON("http://mailpit:8025/api/v1/message/"+S(mi, "ID"), nil)
	}
	expect("email: the image attached, the text plain", S(mfull, "Attachments", 0, "FileName") == "preview-check.png" &&
		int(N(mfull, "Attachments", 0, "Size")) == len(fake.PNG) && J(mfull, "HTML") == "", J(mfull, "Attachments"))

	// 4. A question to alice and bob: the reply page, Telegram's buttons.
	q := call("ask", map[string]any{"to": []any{"alice", "bob"}, "title": "Merge the PR?", "choices": []any{"approve", "reject"}, "resume_url": resume})
	fmt.Printf("--- ask: %s\n", q.Text)
	expect("ask: alice and bob can answer", jsonOf(J(q.Out, "can_answer")) == `["alice","bob"]`, q.Out)
	var tokens []string
	pageLink := regexp.MustCompile(`^http://notify:8080/r/[A-Za-z0-9_-]{22}$`)
	tokenOf := func(u string) string {
		if _, t, ok := strings.Cut(u, "/r/"); ok {
			return t
		}
		return ""
	}
	all := ntfy("notify-sep-alice")
	var qa map[string]any
	if len(all) > 0 {
		qa = all[len(all)-1]
	}
	answerA := ""
	if acts, ok := J(qa, "actions").([]any); ok {
		for _, a := range acts {
			if S(a, "label") == "Answer" {
				answerA = S(a, "url")
			}
		}
	}
	expect("ntfy: the action Answer at the plugin's public_url", pageLink.MatchString(answerA), qa)
	tokens = append(tokens, tokenOf(answerA))
	mailB := mailBy(func(m any) bool {
		return S(m, "Subject") == "Merge the PR?" && S(m, "To", 0, "Address") == "bob@example.com"
	})
	textB := ""
	if mailB != nil {
		textB = S(fetchJSON("http://mailpit:8025/api/v1/message/"+S(mailB, "ID"), nil), "Text")
	}
	answerB := ""
	if m := regexp.MustCompile(`Answer: (\S+)`).FindStringSubmatch(textB); m != nil {
		answerB = m[1]
	}
	tokens = append(tokens, tokenOf(answerB))
	expect("email: bob's own link", pageLink.MatchString(answerB) && answerB != answerA, textB)
	g := fetch("GET", answerA, "", nil)
	short := func(s string) string {
		if len(s) > 300 {
			return s[:300]
		}
		return s
	}
	expect("GET the page: the question, alice, the buttons", g.status == 200 && strings.Contains(g.text, "Answering as alice") && strings.Contains(g.text, `name="choice" value="0"`), short(g.text))
	expect("GET the page: no-store, noindex, a CSP without scripts", g.headers.Get("Cache-Control") == "no-store" && strings.HasPrefix(g.headers.Get("X-Robots-Tag"), "noindex") &&
		strings.HasPrefix(g.headers.Get("Content-Security-Policy"), "default-src 'none';"), g.headers)
	time.Sleep(300 * time.Millisecond)
	expect("a GET decides nothing", len(gs.Resumes()) == 0, gs.Resumes())
	// Telegram: a press by carol (not asked) on alice's message, then
	// alice's.
	var toAlice *fake.TgCall
	for _, x := range tg.Of("sendMessage") {
		if N(x.Body, "chat_id") == 111111111 && x.Body["reply_markup"] != nil {
			toAlice = x
			break
		}
	}
	var msgID int64
	if toAlice != nil && toAlice.Result != nil {
		msgID = toAlice.Result.MessageID
	}
	qid := S(q.Out, "id")
	answerOf := func(id string) map[string]any {
		for _, x := range tg.Of("answerCallbackQuery") {
			if x.Body["callback_query_id"] == id {
				return x.Body
			}
		}
		return nil
	}
	carol := tg.Press(333333333, 111111111, msgID, "a:"+qid+":0")
	until(30*time.Second, func() bool { return answerOf(carol) != nil })
	ca := answerOf(carol)
	expect("Telegram: a press by someone not allowed, an alert", J(ca, "show_alert") == true && S(ca, "text") == "You cannot answer this question.", ca)
	expect("Telegram: it decided nothing", len(gs.Resumes()) == 0, gs.Resumes())
	alice := tg.Press(111111111, 111111111, msgID, "a:"+qid+":0")
	until(30*time.Second, func() bool { return len(gs.Resumes()) == 1 })
	rs := gs.Resumes()
	okResume := len(rs) == 1 && rs[0].Key == key
	if okResume {
		b := map[string]any{}
		for k, v := range rs[0].Body {
			b[k] = v
		}
		b["at"] = "-"
		okResume = jsonOf(b) == `{"at":"-","by":"alice","channel":"telegram","choice":"approve","choices":{"approve":true,"reject":false}}`
	}
	expect("the answer POSTed to resume_url", okResume, rs)
	until(10*time.Second, func() bool { return answerOf(alice) != nil })
	expect("alice's press: recorded", S(answerOf(alice), "text") == "Recorded: approve. Thank you.", tg.Of("answerCallbackQuery"))
	until(10*time.Second, func() bool { return len(tg.Of("editMessageReplyMarkup")) == 2 })
	edits := tg.Of("editMessageReplyMarkup")
	outcome := len(edits) == 2
	var eb []any
	for _, x := range edits {
		eb = append(eb, x.Body)
		outcome = outcome && S(x.Body, "reply_markup", "inline_keyboard", 0, 0, "text") == "approve: alice"
	}
	expect("the buttons became the outcome", outcome, eb)
	pbr := fetch("POST", answerB, "choice=1", map[string]string{"Content-Type": "application/x-www-form-urlencoded"})
	expect("bob's answer after: already decided by alice", pbr.status == 409 && strings.Contains(pbr.text, "Already decided by alice: approve."), short(pbr.text))
	expect("one resume only", len(gs.Resumes()) == 1, gs.Resumes())

	// 5. A question to a room, with an image, withdrawn: its buttons on
	// the photo.
	r := call("ask", map[string]any{"to": "#team/agents", "approvers": []any{"alice"}, "title": "Deploy?", "choices": []any{"yes", "no"}, "resume_url": resume, "image": handed("deploy.png", fake.PNG)})
	var rp *fake.TgCall
	if ps := tg.Of("sendPhoto"); len(ps) > 0 {
		rp = ps[len(ps)-1]
	}
	var rpBody map[string]any
	var rpID int64
	if rp != nil {
		rpBody = rp.Body
		if rp.Result != nil {
			rpID = rp.Result.MessageID
		}
	}
	row, _ := J(rpBody, "reply_markup", "inline_keyboard", 0).([]any)
	expect("a question's photo carries its buttons", len(row) == 2 && N(rpBody, "message_thread_id") == 15, rpBody)
	cancel := call("cancel", map[string]any{"id": S(r.Out, "id")})
	expect("cancel withdraws it", J(cancel.Out, "canceled") == true, cancel.Out)
	withdrawn := func() bool {
		for _, x := range tg.Of("editMessageReplyMarkup") {
			if S(x.Body, "reply_markup", "inline_keyboard", 0, 0, "text") == "Withdrawn" && int64(N(x.Body, "message_id")) == rpID {
				return true
			}
		}
		return false
	}
	until(10*time.Second, withdrawn)
	expect("its buttons say withdrawn, on the photo", withdrawn(), tg.Of("editMessageReplyMarkup"))
	other := call("cancel", map[string]any{"id": qid}, "another-project")
	expect("another project's cancel: unknown", S(other.Out, "status") == "unknown", other.Out)

	// 6. No secret in any output; nothing reached the host outside.
	everything := strings.Join(outputs, "\n")
	secrets := [][2]string{{"the bot's token", bot}, {"the bot token's secret part", bot[strings.IndexByte(bot, ':')+1:]},
		{"ntfy's token", ntfyToken}, {"the SMTP password", smtpPass}, {"the resume key", key}}
	for i, t := range tokens {
		secrets = append(secrets, [2]string{fmt.Sprintf("page token %d", i), t})
	}
	for i, t := range tickets {
		secrets = append(secrets, [2]string{fmt.Sprintf("file ticket %d", i), t})
	}
	for _, s := range secrets {
		// A failed check names the secret, never shows it.
		expect(s[0]+": in no output", s[1] != "" && !strings.Contains(everything, s[1]), "(leaked)")
	}
	time.Sleep(500 * time.Millisecond)
	outsideMu.Lock()
	expect("the plugin called no host outside the preset (the links it was given, an image's url)", len(outside) == 0, outside)
	outsideMu.Unlock()
	var keep []string
	for _, t := range append(tokens, tickets...) {
		if t != "" {
			keep = append(keep, t)
		}
	}
	if err := os.WriteFile("/out/tokens", []byte(strings.Join(keep, "\n")+"\n"), 0o644); err != nil {
		fmt.Printf("FAIL writing /out/tokens: %v\n", err)
		failed = append(failed, "/out/tokens")
	}

	_ = c.Close()
	tg.Close()
	gs.Close()
	_ = ln.Close()
	if len(failed) > 0 {
		fmt.Fprintf(os.Stderr, "FAIL:\n  %s\n", strings.Join(failed, "\n  "))
		os.Exit(1)
	}
	fmt.Println("ok: the destinations the preset's, no host but the preset's, the images from gosidian only, a GET decides nothing, only the people allowed answer, no secret in an output")
}
