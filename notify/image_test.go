package main

// The image of send and ask (with.image): one file of the project, which
// gosidian hands by reference and the plugin fetches from gosidian only
// (the ticket's path at gosidian_api), within limits.image, its size and
// SHA-256 checked, a PNG, JPEG, WebP or GIF by its first bytes. On
// Telegram a photo uploaded (multipart), the text its caption when it fits
// 1024 characters, else the title and the text after it, the buttons on the
// message with the whole text; on ntfy an attachment (a PUT, the fields in
// headers), a server without attachments said in sent[]; by email an
// attachment beside the text. Held in quiet hours: a notice's image
// dropped (the digest says so), a question's kept on the volume until it
// goes.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/daniele-chiappa/gosidian-plugins/notify/internal/fake"
	"github.com/mark3labs/mcp-go/mcp"
)

var (
	png  = fake.PNG
	jpeg = fake.JPEG
	webp = fake.WEBP
	gif  = fake.GIF
	sum  = fake.SHA256
)

func imgDir(p *Preset) []string {
	entries, err := os.ReadDir(filepath.Join(p.StoreDir, "images"))
	if err != nil {
		return []string{}
	}
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Name())
	}
	return out
}

func TestManifestReadsFiles(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	c := ta.newClient()
	defer c.Close()
	mr, err := c.CallTool(context.Background(), mcp.CallToolRequest{Params: mcp.CallToolParams{Name: "gosidian_manifest", Arguments: map[string]any{}}})
	must(t, err)
	man := structured(t, mr).raw
	tl, err := c.ListTools(context.Background(), mcp.ListToolsRequest{})
	must(t, err)
	eq(t, J(man, "permissions", "files"), true)
	// The network is the preset's hosts and gosidian, as before: the files
	// come from gosidian_api.
	eq(t, J(man, "permissions", "network", -1), hostOfURL(f.gs.URL))
	var nodes []any
	for i := 0; i < 3; i++ {
		nodes = append(nodes, []any{J(man, "nodes", i, "name"), J(man, "nodes", i, "files"), J(man, "nodes", i, "file_refs")})
	}
	eq(t, nodes, []any{[]any{"send", []any{"image"}, true}, []any{"ask", []any{"image"}, true}, []any{"cancel", nil, nil}})
	// As a pipeline writes it: a vault path; not required (gosidian then
	// hands none).
	img := J(man, "nodes", 0, "input_schema", "properties", "image")
	match(t, S(img, "description"), `PNG, JPEG, WebP or GIF by its first bytes, at most 8 MiB`)
	eq(t, []any{J(img, "anyOf", 0, "type"), J(img, "anyOf", 1, "type"), J(img, "anyOf", 2, "type")}, []string{"string", "object", "array"})
	for _, i := range []int{0, 1} {
		for _, r := range J(man, "nodes", i, "input_schema", "required").([]any) {
			check(t, r != "image")
		}
	}
	// The tool gosidian calls gets a reference in its place.
	for _, x := range tl.Tools {
		var schema map[string]any
		b, _ := json.Marshal(x.InputSchema)
		if x.RawInputSchema != nil {
			b = x.RawInputSchema
		}
		_ = json.Unmarshal(b, &schema)
		switch x.Name {
		case "send":
			eq(t, J(schema, "properties", "image", "anyOf"), nil)
			check(t, J(schema, "properties", "image") != nil)
		case "cancel":
			eq(t, J(schema, "properties", "image"), nil)
		}
	}
}

func TestSendWithAnImage(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	ref := f.gs.Ref("prova 1 · schermata.png", png, nil)
	o := ok(t, ta, "send", map[string]any{"to": []any{"alice", "#team/agents"}, "title": "Anteprima pronta", "text": "3 passi su 3, nessun errore", "link": "https://example.com/p/1/", "image": ref})
	eq(t, len(f.gs.Fetched()), 1, "fetched once for every destination and channel")
	eq(t, sorted(entryKeys(o.Sent, "to", "channel", "status", "image")), []string{
		"#team/agents/ntfy/sent/sent", "#team/agents/telegram/sent/sent",
		"alice/email/sent/sent", "alice/ntfy/sent/sent", "alice/telegram/sent/sent",
	})
	// Telegram: a photo, uploaded; the text its caption; no other message.
	photos := f.tg.Of("sendPhoto")
	var where []string
	for _, p := range photos {
		where = append(where, jsJSON([]any{p.Body["chat_id"], J(p.Body, "message_thread_id")}))
	}
	eq(t, sorted(where), []string{"[-1009,15]", "[1001,null]"})
	eq(t, len(f.tg.Of("sendMessage")), 0)
	for _, p := range photos {
		match(t, p.Type, `^multipart/form-data; boundary=`)
		eq(t, []string{p.File.Name, p.File.Type, sum(p.File.Data)}, []string{"prova-1-schermata.png", "image/png", sum(png)})
		eq(t, p.Body["caption"], "Anteprima pronta\n\n3 passi su 3, nessun errore\n\nhttps://example.com/p/1/")
		eq(t, J(p.Body, "parse_mode"), nil)
		eq(t, p.Body["photo"], "<file>")
	}
	// ntfy: a PUT to the topic, the bytes and the fields in headers.
	eq(t, sorted(f.ntfy.Puts()), []string{"alice-topic", "team-topic"})
	na := ntfyBy(f, "alice-topic")[0]
	eq(t, []any{na["title"], na["message"], na["priority"], na["click"]}, []any{"Anteprima pronta", "3 passi su 3, nessun errore\n\nhttps://example.com/p/1/", 3, "https://example.com/p/1/"})
	eq(t, na["actions"], []any{map[string]any{"action": "view", "label": "Open the link", "url": "https://example.com/p/1/"}})
	att := na["attachment"].(map[string]any)
	eq(t, []any{att["name"], att["type"], sum(att["data"].([]byte))}, []any{"prova-1-schermata.png", "image/png", sum(png)})
	eq(t, ntfyBy(f, "team-topic")[0]["tags"], []string{"agents"})
	// Email: the text as without an image, the image attached.
	until(t, "the mail", func() bool { return len(f.smtp.Mails()) == 1 })
	parts := partsOf(f.smtp.Mails()[0])
	eq(t, textOf(f.smtp.Mails()[0]), "3 passi su 3, nessun errore\n\nhttps://example.com/p/1/\n")
	var image *part
	for i := range parts {
		if strings.HasPrefix(parts[i].headers["content-type"], "image/") {
			image = &parts[i]
		}
	}
	check(t, image != nil)
	match(t, image.headers["content-type"], `^image/png; name="?prova-1-schermata\.png"?`)
	match(t, image.headers["content-disposition"], `^attachment; filename="?prova-1-schermata\.png"?`)
	eq(t, sum(image.data), sum(png))
	for _, p := range parts {
		check(t, !strings.Contains(p.headers["content-type"], "text/html"), "no HTML part")
	}
	// The ticket is a key: in no output and no log line.
	ticket := fake.TicketOf(ref)
	b, _ := json.Marshal(o.raw)
	check(t, !strings.Contains(string(b), ticket))
	check(t, !strings.Contains(ta.logs.joined(), ticket))
	check(t, ta.logs.some(func(l string) bool {
		return strings.HasPrefix(l, "notice ") && strings.Contains(l, `"image":{"mime":"image/png","size":`)
	}))
}

func pngOf(n int) []byte {
	return append(append([]byte(nil), png[:16]...), make([]byte, n-16)...)
}

func with(ref map[string]any, kv ...any) map[string]any {
	out := map[string]any{}
	for k, v := range ref {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

func TestImageChecks(t *testing.T) {
	f := newFakes(t)
	var outsideMu sync.Mutex
	var outside []string
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	must(t, err)
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		outsideMu.Lock()
		outside = append(outside, r.Method+" "+r.URL.String())
		outsideMu.Unlock()
		_, _ = w.Write(png)
	})}
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()
	outURL := "http://" + ln.Addr().String()
	ta := startApp(t, presetOf(t, f, "limits: {image: 1KiB}\n"), appOpts{})
	no := func(image any, why string) {
		t.Helper()
		match(t, refused(t, ta, "send", map[string]any{"to": "alice", "title": "x", "image": image}), why)
	}
	no(f.gs.Ref("shot.png", []byte("not an image at all, whatever its name says"), nil), `^with\.image "shot\.png": not a PNG, JPEG, WebP or GIF image \(by its first bytes`)
	no(f.gs.Ref("logo.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), nil), `not a PNG, JPEG, WebP or GIF image`)
	no(f.gs.Ref("shot.png", []byte("%PDF-1.7\n"), nil), `not a PNG, JPEG, WebP or GIF image`)
	// Too big: said by gosidian, refused before it is fetched; or found so
	// while it comes.
	before := len(f.gs.Fetched())
	no(f.gs.Ref("big.png", pngOf(2048), nil), `^with\.image "big\.png": 2 KiB, more than 1 KiB \(limits\.image\)$`)
	eq(t, len(f.gs.Fetched()), before, "not fetched")
	no(f.gs.Ref("big.png", pngOf(1500), map[string]any{"size": 100}), `^with\.image "big\.png": more than 1 KiB \(limits\.image\)$`)
	no(f.gs.Ref("shot.png", pngOf(500), map[string]any{"size": 400}), `500 bytes came, gosidian said 400`)
	no(f.gs.Ref("shot.png", pngOf(500), map[string]any{"sha256": strings.Repeat("0", 64)}), `what came is not the file gosidian named \(its SHA-256 differs\)`)
	// Only gosidian's tickets, at gosidian_api: no other host, no other
	// address of gosidian's.
	ref := f.gs.Ref("shot.png", png, nil)
	u := ref["url"].(string)
	no(with(ref, "url", strings.Replace(u, f.gs.URL, outURL, 1)), `its url is not an address of gosidian's \(the preset's gosidian_url or gosidian_api\)`)
	no(with(ref, "url", strings.Replace(u, "127.0.0.1", "localhost", 1)), `not an address of gosidian's`)
	no(with(ref, "url", strings.Replace(u, "http://", "http://user:pw@", 1)), `not an address of gosidian's`)
	no(with(ref, "url", f.gs.URL+"/api/v1/runs/r1/resume?key=k"), `its url is not a file gosidian handed \(/api/v1/run-files/<ticket>\)`)
	no(with(ref, "url", u+"?redirect="+outURL), `not a file gosidian handed`)
	no(with(ref, "url", f.gs.URL+"/api/v1/run-files/../../etc/passwd"), `not a file gosidian handed`)
	no(with(ref, "url", "file:///etc/passwd"), `not an address of gosidian's`)
	// Not a reference: a path gosidian did not resolve, two files, nothing.
	no("attachments/shot.png", `with\.image is not a file gosidian handed by reference`)
	no([]any{ref, ref}, `with\.image: one image, not 2 files`)
	no([]any{}, `with\.image: one image, not 0 files`)
	// A ticket gone (the step's time over, the run ended): its 404.
	gone := f.gs.Ref("shot.png", png, nil)
	f.gs.Forget(fake.TicketOf(gone))
	no(gone, `fetching it from gosidian answered 404 \(a ticket lasts while the step may run\)`)
	// Nothing went anywhere, nothing reached the host outside.
	n := 0
	for _, c := range f.tg.Calls() {
		if c.Method != "getUpdates" {
			n++
		}
	}
	eq(t, n, 0)
	eq(t, len(f.ntfy.Messages()), 0)
	eq(t, len(f.smtp.Mails()), 0)
	outsideMu.Lock()
	eq(t, len(outside), 0)
	outsideMu.Unlock()

	// JPEG and WebP: photos; GIF: a file, which Telegram shows moving. The
	// name's extension is the one the bytes say.
	for _, x := range []struct {
		data         []byte
		name, method string
		sent         string
	}{{jpeg, "a.png", "sendPhoto", "a.jpg"}, {webp, "b", "sendPhoto", "b.webp"}, {gif, "c.gif", "sendDocument", "c.gif"}} {
		r := ok(t, ta, "send", map[string]any{"to": "carol", "title": x.name, "image": f.gs.Ref(x.name, x.data, nil)})
		eq(t, r.Sent[0].Image, "sent")
		call := last(f.tg.Calls())
		eq(t, []string{call.Method, call.File.Name, sum(call.File.Data)}, []string{x.method, x.sent, sum(x.data)})
	}
	eq(t, f.tg.Of("sendDocument")[0].Body["document"], "<file>")

	// gosidian_url another address of gosidian's: the ticket fetched at
	// gosidian_api.
	g := newFakes(t)
	text := regexp.MustCompile(`gosidian_url: .*\n`).ReplaceAllString(presetText(t, g, ""), "gosidian_url: https://gosidian.example.com\ngosidian_api: "+g.gs.URL+"\n")
	v := startApp(t, parse(t, text), appOpts{})
	gref := g.gs.Ref("shot.png", png, nil)
	r := ok(t, v, "send", map[string]any{"to": "carol", "title": "x", "image": with(gref, "url", strings.Replace(gref["url"].(string), g.gs.URL, "https://gosidian.example.com", 1))})
	eq(t, r.Sent[0].Image, "sent")
	eq(t, len(g.gs.Fetched()), 1)
	// No gosidian in the preset: nowhere to fetch an image from.
	h := newFakes(t)
	w := startApp(t, parse(t, regexp.MustCompile(`gosidian_url: .*\n`).ReplaceAllString(presetText(t, h, ""), "")), appOpts{})
	match(t, refused(t, w, "send", map[string]any{"to": "carol", "title": "x", "image": h.gs.Ref("shot.png", png, nil)}), `with\.image: the preset names no gosidian_url \(nor gosidian_api\): the plugin fetches files from gosidian only`)
}

func TestImageLimit(t *testing.T) {
	f := newFakes(t)
	eq(t, presetOf(t, f, "").Limits.Image, float64(8<<20))
	eq(t, presetOf(t, f, "limits: {image: 512KiB}\n").Limits.Image, 512.0*1024)
	eq(t, presetOf(t, f, "limits: {image: 20MB}\n").Limits.Image, 20e6)
	eq(t, presetOf(t, f, "limits: {image: 4096}\n").Limits.Image, 4096.0)
	bad := func(extra, why string) {
		t.Helper()
		_, err := parsePreset(presetText(t, f, extra), "preset", noEnv)
		check(t, err != nil, extra)
		match(t, err.Error(), why)
	}
	bad("limits: {image: 51MB}\n", `limits\.image 48\.6 MiB: from 1 KiB to 50 MB`)
	bad("limits: {image: 100}\n", `limits\.image 100 bytes: from 1 KiB`)
	bad("limits: {image: lots}\n", `limits\.image: "lots" is not a size`)
}

func TestTelegramCaption(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	// A short question: one message, the photo, its caption the text, the
	// buttons on it.
	q := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Approvi la pagina?", "text": "La prova: 7 passi su 7.", "choices": []any{"approva", "rifai", "scarta"}, "resume_url": resumeURL(f.gs.URL), "channels": []any{"telegram"}, "image": f.gs.Ref("shot.png", png, nil)})
	eq(t, q.Sent[0].Image, "sent")
	photo := f.tg.Of("sendPhoto")[0]
	eq(t, photo.Body["caption"], "Approvi la pagina?\n\nLa prova: 7 passi su 7.")
	eq(t, photo.Body["reply_markup"], map[string]any{"inline_keyboard": []any{[]any{
		map[string]any{"text": "approva", "callback_data": "a:" + q.ID + ":0"}, map[string]any{"text": "rifai", "callback_data": "a:" + q.ID + ":1"}, map[string]any{"text": "scarta", "callback_data": "a:" + q.ID + ":2"}}}})
	eq(t, J(photo.Body, "disable_notification"), nil)
	eq(t, len(f.tg.Of("sendMessage")), 0)
	eq(t, ta.question(q.ID).Telegram, []TelegramRef{{Chat: 1001, MessageID: photo.Result.MessageID}})
	// A press on the photo decides; its buttons become the outcome, the
	// caption stays.
	f.tg.Press(1001, 1001, photo.Result.MessageID, "a:"+q.ID+":1")
	until(t, "the resume", func() bool { return len(f.gs.Resumes()) == 1 })
	eq(t, f.gs.Resumes()[0].Body["choice"], "rifai")
	until(t, "the outcome", func() bool { return len(f.tg.Of("editMessageReplyMarkup")) == 1 })
	eq(t, f.tg.Of("editMessageReplyMarkup")[0].Body, map[string]any{"chat_id": 1001, "message_id": photo.Result.MessageID, "reply_markup": map[string]any{"inline_keyboard": []any{[]any{map[string]any{"text": "rifai: alice", "callback_data": "d:" + q.ID}}}}})
	eq(t, len(f.tg.Of("editMessageCaption")), 0)

	// A long text: the photo with the title (silent), then the whole text
	// with the buttons.
	long := "Esito della prova\n" + strings.Repeat("passo superato; ", 90)
	l := ok(t, ta, "ask", map[string]any{"to": "#team/agents", "approvers": []any{"alice"}, "title": "Approvi?", "text": long, "priority": "high", "choices": []any{"approva", "scarta"}, "resume_url": resumeURL(f.gs.URL), "channels": []any{"telegram"}, "image": f.gs.Ref("shot.png", png, nil)})
	eq(t, l.Sent[0].Image, "sent")
	p2 := f.tg.Of("sendPhoto")[1]
	m2 := f.tg.Of("sendMessage")[0]
	eq(t, []any{p2.Body["chat_id"], p2.Body["message_thread_id"], p2.Body["caption"], p2.Body["disable_notification"], J(p2.Body, "reply_markup")}, []any{-1009, 15, "[high] Approvi?", true, nil})
	m2text := S(m2.Body, "text")
	check(t, units(m2text) > 1024 && strings.HasPrefix(m2text, "[high] Approvi?\n\nEsito della prova\npasso superato;"), m2text[:80])
	eq(t, m2.Body["message_thread_id"], 15)
	eq(t, J(m2.Body, "disable_notification"), nil, "the text notifies, once")
	check(t, m2.Result.MessageID > p2.Result.MessageID, "the photo first, then the text")
	var labels []any
	for _, b := range J(m2.Body, "reply_markup", "inline_keyboard", 0).([]any) {
		labels = append(labels, b.(map[string]any)["text"])
	}
	eq(t, labels, []string{"approva", "scarta"})
	eq(t, ta.question(l.ID).Telegram, []TelegramRef{{Chat: -1009, MessageID: m2.Result.MessageID}})
	f.tg.Press(1001, -1009, m2.Result.MessageID, "a:"+l.ID+":0")
	until(t, "the second outcome", func() bool { return len(f.tg.Of("editMessageReplyMarkup")) == 2 })
	eq(t, N(f.tg.Of("editMessageReplyMarkup")[1].Body, "message_id"), float64(m2.Result.MessageID))

	// send: the same; a long text without a title, the photo without a
	// caption.
	ok(t, ta, "send", map[string]any{"to": "carol", "text": strings.Repeat("x", 1100), "image": f.gs.Ref("shot.png", png, nil)})
	p3 := f.tg.Of("sendPhoto")[2]
	eq(t, []any{J(p3.Body, "caption"), p3.Body["disable_notification"]}, []any{nil, true})
	eq(t, units(S(f.tg.Of("sendMessage")[1].Body, "text")), 1100)
	// A text of 1024 exactly fits a caption.
	ok(t, ta, "send", map[string]any{"to": "carol", "text": strings.Repeat("y", 1024), "image": f.gs.Ref("shot.png", png, nil)})
	eq(t, units(S(f.tg.Of("sendPhoto")[3].Body, "caption")), 1024)
	eq(t, len(f.tg.Of("sendMessage")), 2)
	// A low priority: silent, the photo and the text.
	ok(t, ta, "send", map[string]any{"to": "carol", "title": "t", "text": strings.Repeat("z", 1100), "priority": "low", "image": f.gs.Ref("shot.png", png, nil)})
	eq(t, []any{f.tg.Of("sendPhoto")[4].Body["disable_notification"], f.tg.Of("sendMessage")[2].Body["disable_notification"]}, []any{true, true})
}

func TestTelegramPhotoAsFile(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	// A full page's screenshot, too long a side for a photo: a file, the
	// same caption and buttons.
	f.tg.Fail("sendPhoto", fake.TgFail{Code: 400, Description: "Bad Request: PHOTO_INVALID_DIMENSIONS"})
	q := ok(t, ta, "ask", map[string]any{"to": "carol", "title": "Ok?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL), "image": f.gs.Ref("full.png", png, nil)})
	eq(t, []string{q.Sent[0].Status, q.Sent[0].Image, q.Sent[0].Note}, []string{"sent", "sent", ""})
	d := f.tg.Of("sendDocument")[0]
	eq(t, []any{d.Body["caption"], len(J(d.Body, "reply_markup", "inline_keyboard", 0).([]any)), d.File.Name}, []any{"Ok?", 2, "full.png"})
	eq(t, ta.question(q.ID).Telegram, []TelegramRef{{Chat: 1003, MessageID: d.Result.MessageID}})
	check(t, ta.logs.some(func(l string) bool { return strings.HasPrefix(l, "telegram: a photo not taken as one, sent as a file") }))
	// Neither (a group where the bot may not send media): the text alone,
	// with the buttons; the entry says why.
	f.tg.Fail("sendPhoto", fake.TgFail{Code: 400, Description: "Bad Request: not enough rights to send photos to the chat"})
	r := ok(t, ta, "ask", map[string]any{"to": "carol", "title": "Ancora?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL), "image": f.gs.Ref("shot.png", png, nil)})
	eq(t, []string{r.Sent[0].Status, r.Sent[0].Image}, []string{"sent", "dropped"})
	eq(t, r.Sent[0].Note, "Telegram took no image: telegram sendPhoto: 400 Bad Request: not enough rights to send photos to the chat")
	m := last(f.tg.Of("sendMessage"))
	eq(t, []any{m.Body["text"], len(J(m.Body, "reply_markup", "inline_keyboard", 0).([]any))}, []any{"Ancora?", 2})
	eq(t, ta.question(r.ID).Telegram, []TelegramRef{{Chat: 1003, MessageID: m.Result.MessageID}})
	match(t, textOfResult(ta.call("send", map[string]any{"to": "carol", "title": "x", "image": f.gs.Ref("s.png", png, nil)})), `^1 sent: carol$`)
	f.tg.Fail("sendPhoto", fake.TgFail{Code: 400, Description: "Bad Request: PHOTO_INVALID_DIMENSIONS"})
	f.tg.Fail("sendDocument", fake.TgFail{Code: 400, Description: "Bad Request: file must be non-empty"})
	s := ta.call("send", map[string]any{"to": "carol", "title": "x", "image": f.gs.Ref("s.png", png, nil)})
	eq(t, textOfResult(s), "1 sent; 1 without the image: carol")
	// A chat that refuses the bot: failed, as without an image.
	f.tg.Fail("sendPhoto", fake.TgFail{Code: 403, Description: "Forbidden: bot was blocked by the user"})
	b := ta.call("send", map[string]any{"to": "carol", "title": "x", "image": f.gs.Ref("s.png", png, nil)})
	eq(t, b.IsError, true)
	eq(t, textOfResult(b), "nothing went: carol/telegram: telegram sendPhoto: 403 Forbidden: bot was blocked by the user")
	// A topic the bot made, deleted since: made again, the photo sent
	// there.
	ok(t, ta, "send", map[string]any{"to": "#team/errori", "title": "e1", "channels": []any{"telegram"}})
	f.tg.Fail("sendPhoto", fake.TgFail{Code: 400, Description: "Bad Request: message thread not found"})
	again := ok(t, ta, "send", map[string]any{"to": "#team/errori", "title": "e2", "channels": []any{"telegram"}, "image": f.gs.Ref("s.png", png, nil)})
	eq(t, []string{again.Sent[0].Status, again.Sent[0].Image}, []string{"sent", "sent"})
	eq(t, len(f.tg.Of("createForumTopic")), 2)
	eq(t, last(f.tg.Of("sendPhoto")).Body["message_thread_id"], 501)
}

func TestNtfyWithoutAttachments(t *testing.T) {
	f := newFakes(t)
	p := presetOf(t, f, "")
	ta := startApp(t, p, appOpts{})
	f.ntfy.SetAttachments(false)
	a := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Anteprima", "text": "pronta", "channels": []any{"ntfy"}, "image": f.gs.Ref("s.png", png, nil)})
	eq(t, a.Sent, []entry{{To: "alice", Channel: "ntfy", Status: "sent", Image: "dropped", Note: "the ntfy server takes no attachments (its attachment-cache-dir is not set): sent without the image"}})
	eq(t, a.OK, true)
	eq(t, f.ntfy.Puts(), []string{"alice-topic"})
	m0 := f.ntfy.Messages()[0]
	eq(t, []any{m0["title"], m0["message"], J(m0, "attachment")}, []any{"Anteprima", "pronta", nil})
	// Known: not tried again for an hour.
	b := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Ancora", "channels": []any{"ntfy"}, "image": f.gs.Ref("s.png", png, nil)})
	eq(t, b.Sent[0].Image, "dropped")
	eq(t, f.ntfy.Puts(), []string{"alice-topic"})
	eq(t, len(f.ntfy.Messages()), 2)
	ta.stop()
	// An attachment past the server's limit: 413, the message without it;
	// tried again next time.
	f.ntfy.SetAttachments(true)
	ta = startApp(t, p, appOpts{})
	f.ntfy.Fail(fake.NtfyFail{Status: 413, Code: 41301, Error: "invalid request: attachment too large, or bandwidth limit reached"})
	c := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Grande", "channels": []any{"ntfy"}, "image": f.gs.Ref("s.png", png, nil)})
	eq(t, []string{c.Sent[0].Image, c.Sent[0].Note}, []string{"dropped", "ntfy took no attachment (ntfy answered 413: invalid request: attachment too large, or bandwidth limit reached): sent without the image"})
	d := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Piccola", "channels": []any{"ntfy"}, "image": f.gs.Ref("s.png", png, nil)})
	eq(t, d.Sent[0].Image, "sent")
	eq(t, len(f.ntfy.Puts()), 3)
	// A token that may not write: failed, as without an image.
	f.ntfy.Fail(fake.NtfyFail{Status: 403, Code: 40301, Error: "forbidden"})
	match(t, refused(t, ta, "send", map[string]any{"to": "alice", "title": "x", "channels": []any{"ntfy"}, "image": f.gs.Ref("s.png", png, nil)}), `^nothing went: alice/ntfy: ntfy answered 403: forbidden$`)
	// One post at a time, uploads too.
	var wg sync.WaitGroup
	sent := make([]int, 4)
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := ta.call("send", map[string]any{"to": []any{"alice", "#team"}, "title": fmt.Sprintf("n%d", i+1), "channels": []any{"ntfy"}, "image": f.gs.Ref("s.png", png, nil)})
			sent[i] = structured(t, r).Counts.Sent
		}(i)
	}
	wg.Wait()
	eq(t, sent, []int{2, 2, 2, 2})
}

func TestEmailRefusesTheSize(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	f.smtp.SetMax(1500)
	r := ok(t, ta, "send", map[string]any{"to": "dave", "title": "Con immagine", "text": "il testo", "image": f.gs.Ref("s.png", append(append([]byte(nil), png...), bytes.Repeat([]byte{9}, 2000)...), nil)})
	eq(t, r.Sent[0].Image, "dropped")
	match(t, r.Sent[0].Note, `^the SMTP server refused the message with the image \(email: EMESSAGE 552: .*\): sent without it$`)
	eq(t, f.smtp.Refused(), 1)
	until(t, "the mail", func() bool { return len(f.smtp.Mails()) == 1 })
	eq(t, len(partsOf(f.smtp.Mails()[0])), 1)
	eq(t, textOf(f.smtp.Mails()[0]), "il testo\n")
}

func TestQuietHoursAndImages(t *testing.T) {
	f := newFakes(t)
	p := parse(t, strings.Replace(presetText(t, f, ""), "alice: {telegram: 1001, ntfy: alice-topic, email: alice@example.com}", `alice: {telegram: 1001, ntfy: alice-topic, email: alice@example.com, quiet: "22:00-07:00"}`, 1))
	ta := startApp(t, p, appOpts{now: at("23:00")})
	n := ok(t, ta, "send", map[string]any{"to": "alice", "title": "Anteprima della notte", "text": "pronta", "image": f.gs.Ref("s.png", png, nil)})
	eq(t, n.Sent[0], entry{To: "alice", Channel: "telegram", Status: "held", Image: "dropped", Note: "held for the digest of the quiet hours, which carries no image"})
	eq(t, len(imgDir(p)), 0, "a notice's image is not kept")
	ref := f.gs.Ref("domanda.png", jpeg, nil)
	q := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Approvi?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL), "image": ref})
	eq(t, entryKeys(q.Sent, "channel", "status", "image"), []string{"telegram/held/held", "ntfy/held/held", "email/held/held"})
	eq(t, imgDir(p), []string{sum(jpeg)})
	st, _ := os.Stat(filepath.Join(p.StoreDir, "images", sum(jpeg)))
	eq(t, st.Mode().Perm(), os.FileMode(0o600))
	st, _ = os.Stat(filepath.Join(p.StoreDir, "images"))
	eq(t, st.Mode().Perm(), os.FileMode(0o700))
	// The run's tickets are gone by morning.
	f.gs.ForgetAll()
	fetched := len(f.gs.Fetched())
	ta.setNow(at("06:30", "2026-10-21"))
	ta.tick()
	eq(t, imgDir(p), []string{sum(jpeg)}, "kept while it is held")
	ta.stop()
	ta = startApp(t, p, appOpts{now: at("07:00", "2026-10-21")})
	ta.tick()
	eq(t, len(f.gs.Fetched()), fetched, "nothing fetched again")
	// The digest: text, the notice's image said, not sent.
	digest := S(tgTo(f, "sendMessage", 1001)[0].Body, "text")
	eq(t, digest, "1 notifications while quiet\n\n23:00 Anteprima della notte [image]\npronta")
	// The question: with its image, from the volume, on each channel.
	photo := tgTo(f, "sendPhoto", 1001)[0]
	eq(t, []any{photo.Body["caption"], sum(photo.File.Data), photo.File.Name}, []any{"Approvi?", sum(jpeg), "domanda.jpg"})
	check(t, photo.Body["reply_markup"] != nil)
	var put map[string]any
	for _, m := range f.ntfy.Messages() {
		if m["attachment"] != nil {
			put = m
		}
	}
	eq(t, []any{put["title"], sum(put["attachment"].(map[string]any)["data"].([]byte))}, []any{"Approvi?", sum(jpeg)})
	until(t, "the question by mail", func() bool {
		for _, m := range f.smtp.Mails() {
			for _, x := range partsOf(m) {
				if strings.HasPrefix(x.headers["content-type"], "image/jpeg") {
					return true
				}
			}
		}
		return false
	})
	// Sent: its image no longer kept.
	ta.tick()
	eq(t, imgDir(p), []string{})
	// A question withdrawn while held: its image goes too.
	ta.setNow(at("23:30", "2026-10-21"))
	w := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Ritirata", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL), "image": f.gs.Ref("w.png", png, nil), "channels": []any{"ntfy"}})
	eq(t, imgDir(p), []string{sum(png)})
	ok(t, ta, "cancel", map[string]any{"id": w.ID})
	ta.tick()
	eq(t, imgDir(p), []string{})
	// An urgent question passes the quiet hours, its image with it.
	u := ok(t, ta, "ask", map[string]any{"to": "alice", "title": "Subito", "priority": "urgent", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL), "image": f.gs.Ref("u.png", png, nil), "channels": []any{"telegram"}})
	eq(t, []string{u.Sent[0].Status, u.Sent[0].Image}, []string{"sent", "sent"})
	eq(t, imgDir(p), []string{})
	// The state keeps what an image is, never its bytes nor its ticket.
	state, _ := os.ReadFile(filepath.Join(p.StoreDir, "state.json"))
	check(t, !strings.Contains(string(state), fake.TicketOf(ref)))
	check(t, !strings.Contains(string(state), base64.StdEncoding.EncodeToString(png)[:40]))
	check(t, strings.Contains(string(state), sum(jpeg)))
}

func TestGroupingWithAnImage(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, "limits: {group_window: 5m}\n"), appOpts{now: at("10:00")})
	a := ok(t, ta, "send", map[string]any{"to": "carol", "title": "Prova fallita", "key": "prova", "image": f.gs.Ref("s.png", png, nil)})
	eq(t, a.Sent[0].Image, "sent")
	ta.setNow(at("10:01"))
	b := ok(t, ta, "send", map[string]any{"to": "carol", "title": "Prova fallita", "key": "prova", "image": f.gs.Ref("s.png", png, nil)})
	eq(t, b.Sent, []entry{{To: "carol", Channel: "telegram", Status: "grouped"}})
	ta.setNow(at("10:05"))
	ta.tick()
	eq(t, len(f.tg.Of("sendPhoto")), 1)
	eq(t, last(f.tg.Of("sendMessage")).Body["text"], "Prova fallita (+1)")
}

func TestNoSecretWhereAnImageGoesWrong(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	ref := f.gs.Ref("s.png", png, nil)
	ticket := fake.TicketOf(ref)
	f.tg.Fail("sendPhoto", fake.TgFail{Code: 401, Description: "Unauthorized: " + testSecrets.TelegramToken + " for " + ref["url"].(string)})
	f.ntfy.Fail(fake.NtfyFail{Status: 401, Error: "the token " + testSecrets.NtfyToken + " is not valid"})
	r := ta.call("send", map[string]any{"to": "alice", "title": "x", "image": ref})
	ob, _ := json.Marshal(r)
	out := string(ob)
	match(t, out, `telegram sendPhoto: 401 Unauthorized: \[secret\] for http://127\.0\.0\.1:\d+/api/v1/run-files/\[secret\]`)
	match(t, out, `ntfy answered 401: the token \[secret\] is not valid`)
	// A ticket gone: its error names no address.
	f.gs.ForgetAll()
	g := ta.call("send", map[string]any{"to": "alice", "title": "x", "image": f.gs.Ref("s.png", png, nil)})
	gone := ta.call("send", map[string]any{"to": "alice", "title": "x", "image": with(ref)})
	gb, _ := json.Marshal(g)
	goneb, _ := json.Marshal(gone)
	all := strings.Join(append([]string{out, string(gb), string(goneb)}, ta.logs.all()...), "\n")
	for _, v := range []string{testSecrets.TelegramToken, strings.SplitN(testSecrets.TelegramToken, ":", 2)[1], testSecrets.NtfyToken, ticket} {
		check(t, !strings.Contains(all, v), v[:6]+"… leaked")
	}
	match(t, string(goneb), `fetching it from gosidian answered 404`)
}

func TestReplyTokenAndImageTogether(t *testing.T) {
	f := newFakes(t)
	ta := startApp(t, presetOf(t, f, ""), appOpts{})
	q := ok(t, ta, "ask", map[string]any{"to": "bob", "title": "Approvi?", "choices": []any{"sì", "no"}, "resume_url": resumeURL(f.gs.URL), "channels": []any{"ntfy", "email"}, "image": f.gs.Ref("s.png", png, nil)})
	eq(t, entryKeys(q.Sent, "image"), []string{"sent", "sent"})
	n := f.ntfy.Messages()[0]
	tok := tokenOf(S(n, "click"))
	check(t, tok != "")
	eq(t, J(n, "actions", 0), map[string]any{"action": "view", "label": "Answer", "url": ta.preset.PublicURL + "/r/" + tok, "clear": true})
	eq(t, sum(n["attachment"].(map[string]any)["data"].([]byte)), sum(png))
	until(t, "the mail", func() bool { return len(f.smtp.Mails()) == 1 })
	match(t, textOf(f.smtp.Mails()[0]), `^sì / no\n\nAnswer: http://127\.0\.0\.1:\d+/r/[A-Za-z0-9_-]{22}\n$`)
	eq(t, len(partsOf(f.smtp.Mails()[0])), 2)
}
