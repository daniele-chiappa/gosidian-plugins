package main

// What the plugin keeps on its volume, in one file (state.json, mode 600,
// written whole and renamed, so a stop never leaves half of it): the
// messages held in quiet hours, the open grouping windows, the counts of
// the hourly caps, the open questions (their tokens as SHA-256 hashes,
// never the tokens), the answers still to hand gosidian, the Telegram
// topics the bot made and the offset of its updates. It survives a
// restart; a file that does not parse is set aside, and the plugin starts
// empty. Beside it, images/: the image of each question held in quiet
// hours (its SHA-256 its name, mode 600), until the question goes or
// closes; gosidian's ticket for it lasts only while the step may run. The
// file is the one the plugin wrote before it was Go: it reads it as it is.

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

// Msg is a message as a node gave it, made plain.
type Msg struct {
	Project  string `json:"project"`
	Title    string `json:"title"`
	Text     string `json:"text"`
	Link     string `json:"link"`
	Priority string `json:"priority"`
	Key      string `json:"key,omitempty"`
	// Image: the node's image, without its bytes (a digest says there
	// was one).
	Image *ImageMeta `json:"image,omitempty"`
}

// Held is a message for a destination in its quiet hours, or a question
// to send it when they end; count, the same key held again.
type Held struct {
	Dest     string   `json:"dest"`
	Channels []string `json:"channels"`
	At       int64    `json:"at"`
	Msg      *Msg     `json:"msg,omitempty"`
	Question string   `json:"question,omitempty"`
	Count    int      `json:"count,omitempty"`
	// Tries: how many times it did not go when the quiet hours ended, its
	// channel not there; Next, when it goes again.
	Tries int   `json:"tries,omitempty"`
	Next  int64 `json:"next,omitempty"`
}

// Group is the window of a key to a destination: until it ends, the same
// key is counted, not sent; at its end, one message says how many came.
type Group struct {
	Dest     string   `json:"dest"`
	Project  string   `json:"project"`
	Key      string   `json:"key"`
	Until    int64    `json:"until"`
	Count    int      `json:"count"`
	Channels []string `json:"channels"`
	Last     *Msg     `json:"last,omitempty"`
}

// Decision is how a question was decided.
type Decision struct {
	Choice  string `json:"choice"`
	Index   int    `json:"index"`
	By      string `json:"by"`
	Channel string `json:"channel"`
	At      int64  `json:"at"`
}

// TelegramRef is a message of a question on Telegram.
type TelegramRef struct {
	Chat      int64 `json:"chat"`
	MessageID int64 `json:"message_id"`
}

// Question is a question of the ask node.
type Question struct {
	ID       string   `json:"id"`
	Project  string   `json:"project"`
	Run      *string  `json:"run"`
	Title    string   `json:"title"`
	Text     string   `json:"text"`
	Link     string   `json:"link"`
	Priority string   `json:"priority"`
	Choices  []string `json:"choices"`
	// Allowed are the people who may answer; Tokens maps the SHA-256 of a
	// token to its person.
	Allowed []string          `json:"allowed"`
	Tokens  map[string]string `json:"tokens"`
	// Resume is where the answer goes: gosidian's resume_url, at
	// gosidian_api.
	Resume   string    `json:"resume"`
	Created  int64     `json:"created"`
	Expires  int64     `json:"expires"`
	Status   string    `json:"status"`
	Decision *Decision `json:"decision,omitempty"`
	// Telegram are the messages of the question, whose buttons become its
	// outcome.
	Telegram []TelegramRef `json:"telegram"`
	Closed   *int64        `json:"closed,omitempty"`
	// Image: the node's image; its bytes on the volume while it is held.
	Image *ImageMeta `json:"image,omitempty"`
}

// Resume is an answer still to hand gosidian.
type Resume struct {
	Question string `json:"question"`
	Body     string `json:"body"`
	Attempts int    `json:"attempts"`
	Next     int64  `json:"next"`
}

// Topic is a Telegram topic the bot made.
type Topic struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Data is state.json.
type Data struct {
	V              int                          `json:"v"`
	TelegramOffset int64                        `json:"telegram_offset"`
	Topics         map[string]map[string]*Topic `json:"topics"`
	Rates          map[string][]int64           `json:"rates"`
	Groups         map[string]*Group            `json:"groups"`
	Held           []*Held                      `json:"held"`
	Questions      map[string]*Question         `json:"questions"`
	Outbox         []*Resume                    `json:"outbox"`
	// Dropped: how many held messages a destination lost past limits.held,
	// said in its digest.
	Dropped map[string]int `json:"dropped,omitempty"`
}

func emptyData() *Data {
	return &Data{V: 1, Topics: map[string]map[string]*Topic{}, Rates: map[string][]int64{}, Groups: map[string]*Group{},
		Held: []*Held{}, Questions: map[string]*Question{}, Outbox: []*Resume{}}
}

const idAlphabet = "abcdefghijklmnopqrstuvwxyz234567"

var (
	// idRE: an id, 80 random bits in base32, 16 characters; short enough
	// for a Telegram button's data.
	idRE = regexp.MustCompile(`^[a-z2-7]{16}$`)
	// tokenRE: a token, 128 random bits, base64url, 22 characters.
	tokenRE  = regexp.MustCompile(`^[A-Za-z0-9_-]{22}$`)
	sha256RE = regexp.MustCompile(`^[0-9a-f]{64}$`)
	idEnc    = base32.NewEncoding(idAlphabet).WithPadding(base32.NoPadding)
)

const idSource = `^[a-z2-7]{16}$`

func newID() string {
	b := make([]byte, 10)
	_, _ = rand.Read(b)
	return idEnc.EncodeToString(b)
}

func newToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)
}

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// Store is the plugin's volume. Its data is the caller's to guard (the
// plugin's lock).
type Store struct {
	Dir    string
	File   string
	Images string
	Data   *Data
	tokens map[string]string
	log    func(string, ...any)
}

// NewStore is the store of a folder.
func NewStore(dir string, log func(string, ...any)) *Store {
	if log == nil {
		log = func(string, ...any) {}
	}
	return &Store{Dir: dir, File: filepath.Join(dir, "state.json"), Images: filepath.Join(dir, "images"), Data: emptyData(),
		tokens: map[string]string{}, log: log}
}

// Open reads the state, or starts empty.
func (s *Store) Open(now int64) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	b, err := os.ReadFile(s.File)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err == nil {
		d, perr := parseData(b)
		if perr != nil {
			aside := s.File + ".broken-" + strconv.FormatInt(now, 10)
			if err := os.Rename(s.File, aside); err != nil {
				return err
			}
			s.log("the state did not parse: set aside, starting empty", "file", aside, "error", perr.Error())
			d = emptyData()
		}
		s.Data = d
	}
	s.tokens = map[string]string{}
	for _, q := range s.Data.Questions {
		for h := range q.Tokens {
			s.tokens[h] = q.ID
		}
	}
	return nil
}

func parseData(b []byte) (*Data, error) {
	var probe struct {
		V json.RawMessage `json:"v"`
	}
	if err := json.Unmarshal(b, &probe); err != nil {
		return nil, err
	}
	if string(probe.V) != "1" {
		v := string(probe.V)
		if v == "" {
			v = "undefined"
		}
		return nil, fmt.Errorf("version %s", v)
	}
	d := emptyData()
	if err := json.Unmarshal(b, d); err != nil {
		return nil, err
	}
	if d.Topics == nil {
		d.Topics = map[string]map[string]*Topic{}
	}
	if d.Rates == nil {
		d.Rates = map[string][]int64{}
	}
	if d.Groups == nil {
		d.Groups = map[string]*Group{}
	}
	if d.Held == nil {
		d.Held = []*Held{}
	}
	if d.Questions == nil {
		d.Questions = map[string]*Question{}
	}
	if d.Outbox == nil {
		d.Outbox = []*Resume{}
	}
	for id, q := range d.Questions {
		if q == nil {
			delete(d.Questions, id)
			continue
		}
		if q.Tokens == nil {
			q.Tokens = map[string]string{}
		}
		if q.Telegram == nil {
			q.Telegram = []TelegramRef{}
		}
	}
	return d, nil
}

// Save writes the state whole, then renames it over the old one.
func (s *Store) Save() error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(s.Data); err != nil {
		return err
	}
	b := bytes.TrimRight(buf.Bytes(), "\n")
	tmp := s.File + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.File)
}

// PutImage keeps an image's bytes on the volume, by its SHA-256.
func (s *Store) PutImage(i *Image) error {
	if !sha256RE.MatchString(i.SHA256) {
		return errors.New("an image without its SHA-256")
	}
	if err := os.MkdirAll(s.Images, 0o700); err != nil {
		return err
	}
	file := filepath.Join(s.Images, i.SHA256)
	if _, err := os.Stat(file); err == nil {
		return nil
	}
	tmp := file + ".tmp"
	if err := os.WriteFile(tmp, i.Data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, file)
}

// Image gives an image kept on the volume, its bytes checked, or nil when
// it is not there (or not what it was).
func (s *Store) Image(m *ImageMeta) *Image {
	if m == nil || !sha256RE.MatchString(m.SHA256) {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(s.Images, m.SHA256))
	if err != nil {
		return nil
	}
	h := sha256.Sum256(data)
	if hex.EncodeToString(h[:]) != m.SHA256 {
		return nil
	}
	return &Image{ImageMeta: *m, Data: data}
}

// SweepImages removes the images no held question needs.
func (s *Store) SweepImages() {
	keep := map[string]bool{}
	for _, h := range s.Data.Held {
		if h.Question == "" {
			continue
		}
		if q := s.Data.Questions[h.Question]; q != nil && q.Image != nil && q.Status == "open" {
			keep[q.Image.SHA256] = true
		}
	}
	entries, err := os.ReadDir(s.Images)
	if err != nil {
		return
	}
	for _, e := range entries {
		if keep[e.Name()] {
			continue
		}
		if err := os.RemoveAll(filepath.Join(s.Images, e.Name())); err != nil {
			s.log("an image of the volume not removed", "error", err.Error())
		}
	}
}

// Token gives a person a token for a question: its hash is kept, the
// token itself only goes in the person's link. A person has one live
// token per question: a new one replaces the old.
func (s *Store) Token(q *Question, person string) string {
	for h, p := range q.Tokens {
		if p == person {
			delete(q.Tokens, h)
			delete(s.tokens, h)
		}
	}
	t := newToken()
	h := hashToken(t)
	q.Tokens[h] = person
	s.tokens[h] = q.ID
	return t
}

// ByToken finds the question and the person of a token.
func (s *Store) ByToken(t string) (*Question, string) {
	if !tokenRE.MatchString(t) {
		return nil, ""
	}
	h := hashToken(t)
	id, ok := s.tokens[h]
	if !ok {
		return nil, ""
	}
	q := s.Data.Questions[id]
	if q == nil {
		return nil, ""
	}
	person, ok := q.Tokens[h]
	if !ok || person == "" {
		return nil, ""
	}
	return q, person
}

// Forget removes a question, and its tokens.
func (s *Store) Forget(id string) {
	q := s.Data.Questions[id]
	if q == nil {
		return
	}
	for h := range q.Tokens {
		delete(s.tokens, h)
	}
	delete(s.Data.Questions, id)
}
