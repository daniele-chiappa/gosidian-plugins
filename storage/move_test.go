package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/webdav"
)

// A file is never moved in the place of a folder: a WebDAV server asked to
// overwrite removes the folder with all it holds.
func TestMove_NeverOntoAFolder(t *testing.T) {
	for _, kind := range []string{KindWebDAV, KindLocal} {
		t.Run(kind, func(t *testing.T) {
			dir := seed(t)
			s := newSource(SourceConfig{Name: "loc", Kind: KindLocal, Path: dir, Move: true})
			if kind == KindWebDAV {
				ts, _ := davServer(t, dir)
				s = webdavSource(t, ts.URL+"/", credentials(t, "u", "p"), true)
			}
			if _, err := s.Move(context.Background(), "a.txt", "2024"); err == nil || !strings.Contains(err.Error(), "there already") {
				t.Errorf("a file onto a folder: %v", err)
			}
			for _, f := range []string{"a.txt", "2024/b.pdf", "2024/sub/d.txt"} {
				if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
					t.Errorf("%s is gone", f)
				}
			}
		})
	}
}

// A server that fails when asked what is at the new name moves nothing:
// what is there is not known.
func TestMove_UnknownDestination(t *testing.T) {
	dir := seed(t)
	write(t, dir, "done/a.txt", "the earlier one")
	h := &webdav.Handler{FileSystem: webdav.Dir(dir), LockSystem: webdav.NewMemLS()}
	moves := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "MOVE" {
			moves++
		}
		if r.Method == "PROPFIND" && r.URL.Path == "/done/a.txt" {
			http.Error(w, "not now", http.StatusNotImplemented)
			return
		}
		h.ServeHTTP(w, r)
	}))
	defer ts.Close()
	s := webdavSource(t, ts.URL+"/", credentials(t, "u", "p"), true)
	if _, err := s.Move(context.Background(), "a.txt", "done/a.txt"); err == nil {
		t.Error("moved")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "done", "a.txt")); string(b) != "the earlier one" || moves != 0 {
		t.Errorf("done/a.txt is %q after %d moves", b, moves)
	}
}

// An exported document goes with its ticket, however its end is found.
func TestTickets_ExpiredExport(t *testing.T) {
	now := time.Now()
	tk := newTickets(time.Minute)
	tk.now = func() time.Time { return now }
	local := filepath.Join(t.TempDir(), "export")
	if err := os.WriteFile(local, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	id := tk.add("drive", "Doc", local)
	now = now.Add(2 * time.Minute)
	if _, ok := tk.get(id); ok {
		t.Error("an expired ticket")
	}
	if _, err := os.Stat(local); !os.IsNotExist(err) {
		t.Error("the exported file stays, and no ticket names it any more")
	}
}
