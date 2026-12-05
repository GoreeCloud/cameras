package nvr

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const secret = "012345678901234567890123456789012345"

func TestBoundary(t *testing.T) {
	s, e := OpenStore(filepath.Join(t.TempDir(), "data"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Handler(s, "short", "127.0.0.1:8789", ""); e == nil {
		t.Fatal("weak token")
	}
	if _, e = Handler(s, secret, "0.0.0.0:8789", ""); e == nil {
		t.Fatal("public binding")
	}
	h, e := Handler(s, secret, "127.0.0.1:8789", "")
	if e != nil {
		t.Fatal(e)
	}
	cases := []struct {
		name, method, path, host, origin, token string
		code                                    int
	}{
		{"anonymous", "GET", "/api/v1/status", "127.0.0.1:8789", "", "", 401},
		{"wrong token", "GET", "/api/v1/status", "127.0.0.1:8789", "", "incorrect", 401},
		{"authorized", "GET", "/api/v1/status", "127.0.0.1:8789", "", secret, 200},
		{"foreign host", "GET", "/api/v1/status", "evil.example", "", secret, 403},
		{"foreign origin", "GET", "/api/v1/status", "127.0.0.1:8789", "http://evil.example", secret, 403},
		{"write denied", "POST", "/api/v1/status", "127.0.0.1:8789", "", secret, 405},
		{"unknown", "GET", "/api/v1/unknown", "127.0.0.1:8789", "", secret, 404},
		{"invalid media", "GET", "/api/v1/media/invalid", "127.0.0.1:8789", "", secret, 404},
		{"data path", "GET", "/data/secret", "127.0.0.1:8789", "", secret, 404},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest(c.method, c.path, nil)
			req.Host = c.host
			if c.origin != "" {
				req.Header.Set("Origin", c.origin)
			}
			if c.token != "" {
				req.Header.Set("Authorization", "Bearer "+c.token)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != c.code {
				t.Fatalf("%d != %d", w.Code, c.code)
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("cache policy")
			}
		})
	}
}
func TestRecording(t *testing.T) {
	if _, e := exec.LookPath("ffmpeg"); e != nil {
		t.Fatal("ffmpeg required for acceptance")
	}
	dir := filepath.Join(t.TempDir(), "media")
	s, e := OpenStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.RecordFixture(context.Background())
	if e != nil {
		t.Fatal(e)
	}
	if r.Bytes == 0 || !r.Synthetic {
		t.Fatal(r)
	}
	reopened, e := OpenStore(dir)
	if e != nil {
		t.Fatal(e)
	}
	records, e := reopened.List()
	if e != nil || len(records) != 1 || records[0].ID != r.ID {
		t.Fatalf("%v %v", records, e)
	}
	_, b, e := reopened.Media(r.ID)
	if e != nil || len(b) < 100 || !strings.Contains(string(b[:32]), "ftyp") {
		t.Fatal("bad mp4", e)
	}
	h, e := Handler(reopened, secret, "127.0.0.1:8789", "")
	if e != nil {
		t.Fatal(e)
	}
	req := httptest.NewRequest("GET", "/api/v1/media/"+r.ID, nil)
	req.Host = "127.0.0.1:8789"
	req.Header.Set("Authorization", "Bearer "+secret)
	req.Header.Set("Range", "bytes=0-15")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusPartialContent || w.Body.Len() != 16 {
		t.Fatal(w.Code, w.Body.Len())
	}
	if e = os.WriteFile(filepath.Join(dir, r.ID+".mp4"), []byte("corrupt"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, _, e = reopened.Media(r.ID); e == nil {
		t.Fatal("corruption accepted")
	}
	if _, e = reopened.List(); e == nil {
		t.Fatal("corrupt recording hidden")
	}
}
func TestPrivateDirectory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "open")
	if e := os.Mkdir(dir, 0755); e != nil {
		t.Fatal(e)
	}
	if _, e := OpenStore(dir); e == nil {
		t.Fatal("public dir accepted")
	}
}

func TestStaticBoundary(t *testing.T) {
	dir := t.TempDir()
	store, e := OpenStore(filepath.Join(dir, "media"))
	if e != nil {
		t.Fatal(e)
	}
	if _, e = Handler(store, secret, "127.0.0.1:8789", store.dir); e == nil {
		t.Fatal("media directory accepted as web root")
	}
	web := filepath.Join(dir, "web")
	if e = os.MkdirAll(filepath.Join(web, "assets"), 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "outside"), []byte("synthetic outside file"), 0600); e != nil {
		t.Fatal(e)
	}
	if e = os.Symlink(filepath.Join(dir, "outside"), filepath.Join(web, "assets", "escape")); e != nil {
		t.Fatal(e)
	}
	h, e := Handler(store, secret, "127.0.0.1:8789", web)
	if e != nil {
		t.Fatal(e)
	}
	for _, path := range []string{"/", "/assets/", "/assets/escape"} {
		q := httptest.NewRequest("GET", path, nil)
		q.Host = "127.0.0.1:8789"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, q)
		if w.Code != 404 {
			t.Fatalf("%s: %d", path, w.Code)
		}
	}
	if e = os.WriteFile(filepath.Join(web, "index.html"), []byte("<h1>Fixture preview</h1>"), 0600); e != nil {
		t.Fatal(e)
	}
	q := httptest.NewRequest("GET", "/", nil)
	q.Host = "127.0.0.1:8789"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, q)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Fixture preview") {
		t.Fatal("static index not served")
	}
}
