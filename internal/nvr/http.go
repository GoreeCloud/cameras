package nvr

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const Version = "0.1.0-dev"

func LoopbackAddress(addr string) bool {
	h, p, e := net.SplitHostPort(addr)
	return e == nil && p != "" && h == "127.0.0.1"
}
func Handler(store *Store, token, addr, webDir string) (http.Handler, error) {
	if len(token) < 32 || strings.ContainsAny(token, "\r\n\t ") {
		return nil, errors.New("CAMERAS_TOKEN must contain at least 32 non-whitespace characters")
	}
	if !LoopbackAddress(addr) {
		return nil, errors.New("preview requires 127.0.0.1 binding")
	}
	want := sha256.Sum256([]byte("Bearer " + token))
	_, port, _ := net.SplitHostPort(addr)
	if webDir != "" {
		abs, e := filepath.Abs(webDir)
		if e != nil {
			return nil, e
		}
		if rel, e := filepath.Rel(store.dir, abs); e != nil || rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))) {
			return nil, errors.New("web root must not be inside recording storage")
		}
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' blob: data:; media-src 'self' blob:; connect-src 'self'; object-src 'none'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.Host != "127.0.0.1:"+port && r.Host != "localhost:"+port {
			http.Error(w, "invalid host", http.StatusForbidden)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "invalid origin", http.StatusForbidden)
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", 405)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			got := sha256.Sum256([]byte(r.Header.Get("Authorization")))
			if subtle.ConstantTimeCompare(want[:], got[:]) != 1 {
				w.Header().Set("WWW-Authenticate", "Bearer")
				http.Error(w, "unauthorized", 401)
				return
			}
			if r.URL.Path == "/api/v1/status" || r.URL.Path == "/api/v1/cameras" || r.URL.Path == "/api/v1/recordings" {
				records, e := store.List()
				if e != nil {
					http.Error(w, "recording store requires inspection", 503)
					return
				}
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/v1/status":
					json.NewEncoder(w).Encode(map[string]any{"version": Version, "mode": "synthetic-only", "recordings": len(records), "live_ingestion": false, "ai_detection": false})
				case "/api/v1/cameras":
					json.NewEncoder(w).Encode([]map[string]any{{"id": "synthetic-01", "name": "Synthetic test camera", "mode": "fixture", "live": false}})
				default:
					json.NewEncoder(w).Encode(records)
				}
				return
			}
			const prefix = "/api/v1/media/"
			if strings.HasPrefix(r.URL.Path, prefix) {
				id := strings.TrimPrefix(r.URL.Path, prefix)
				if !idPattern.MatchString(id) {
					http.NotFound(w, r)
					return
				}
				rec, b, e := store.Media(id)
				if e != nil {
					if errors.Is(e, os.ErrNotExist) {
						http.NotFound(w, r)
					} else {
						http.Error(w, "media unavailable", 503)
					}
					return
				}
				w.Header().Set("Content-Type", "video/mp4")
				http.ServeContent(w, r, id+".mp4", rec.Created, bytes.NewReader(b))
				return
			}
			http.NotFound(w, r)
			return
		}
		if webDir != "" && (r.URL.Path == "/" || r.URL.Path == "/index.html" || strings.HasPrefix(r.URL.Path, "/assets/")) {
			// Serve only a regular file inside the confined static root; no directory listing.
			name := strings.TrimPrefix(r.URL.Path, "/")
			if name == "" {
				name = "index.html"
			}
			if filepath.Clean(name) != name || strings.HasPrefix(name, "..") {
				http.NotFound(w, r)
				return
			}
			root, e := os.OpenRoot(webDir)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			defer root.Close()
			f, e := root.Open(name)
			if e != nil {
				http.NotFound(w, r)
				return
			}
			defer f.Close()
			fi, e := f.Stat()
			if e != nil || !fi.Mode().IsRegular() {
				http.NotFound(w, r)
				return
			}
			http.ServeContent(w, r, name, fi.ModTime(), f)
			return
		}
		http.NotFound(w, r)
	}), nil
}
func Server(h http.Handler, addr string) *http.Server {
	return &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 30 * time.Second, MaxHeaderBytes: 16 << 10}
}
