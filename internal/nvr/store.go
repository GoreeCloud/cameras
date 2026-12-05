package nvr

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"time"
)

const MaxMedia = 16 << 20
const MaxRecords = 200

var idPattern = regexp.MustCompile("^[a-f0-9]{32}$")

type Recording struct {
	ID        string    `json:"id"`
	Camera    string    `json:"camera"`
	Created   time.Time `json:"created"`
	Duration  int       `json:"duration_seconds"`
	Bytes     int64     `json:"bytes"`
	SHA256    string    `json:"sha256"`
	Synthetic bool      `json:"synthetic"`
}
type Store struct{ dir string }

func OpenStore(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	fi, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if !fi.IsDir() || fi.Mode().Perm()&0077 != 0 {
		return nil, errors.New("data directory must be private (0700), not a symlink")
	}
	return &Store{abs}, nil
}
func (s *Store) read(name string, limit int64) ([]byte, error) {
	root, err := os.OpenRoot(s.dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, errors.New("invalid file")
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > limit {
		return nil, errors.New("file exceeds limit")
	}
	return b, nil
}
func (s *Store) metadata(id string) (Recording, error) {
	var r Recording
	if !idPattern.MatchString(id) {
		return r, os.ErrNotExist
	}
	b, err := s.read(id+".json", 4096)
	if err != nil {
		return r, err
	}
	if err = json.Unmarshal(b, &r); err != nil {
		return r, err
	}
	if r.ID != id || r.Camera != "synthetic-01" || !r.Synthetic || r.Duration != 4 || r.Bytes <= 0 || r.Bytes > MaxMedia || len(r.SHA256) != 64 || r.Created.IsZero() {
		return r, errors.New("invalid metadata")
	}
	return r, nil
}
func (s *Store) Media(id string) (Recording, []byte, error) {
	r, err := s.metadata(id)
	if err != nil {
		return r, nil, err
	}
	b, err := s.read(id+".mp4", MaxMedia)
	if err != nil {
		return r, nil, err
	}
	sum := sha256.Sum256(b)
	if int64(len(b)) != r.Bytes || hex.EncodeToString(sum[:]) != r.SHA256 {
		return r, nil, errors.New("media integrity mismatch")
	}
	return r, b, nil
}
func (s *Store) List() ([]Recording, error) {
	entries, err := os.ReadDir(s.dir)
	if err != nil {
		return nil, err
	}
	if len(entries) > MaxRecords*3 {
		return nil, errors.New("store exceeds preview capacity")
	}
	result := []Recording{}
	for _, e := range entries {
		name := e.Name()
		if len(name) != 37 || filepath.Ext(name) != ".json" {
			continue
		}
		r, _, err := s.Media(name[:32])
		if err != nil {
			return nil, fmt.Errorf("invalid recording manifest: %w", err)
		}
		result = append(result, r)
		if len(result) > MaxRecords {
			return nil, errors.New("recording limit exceeded")
		}
	}
	sort.Slice(result, func(i, j int) bool { return result[i].Created.After(result[j].Created) })
	return result, nil
}
func syncDir(dir string) error {
	f, e := os.Open(dir)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func syncFile(path string) error {
	f, e := os.OpenFile(path, os.O_RDWR, 0)
	if e != nil {
		return e
	}
	defer f.Close()
	return f.Sync()
}
func (s *Store) RecordFixture(ctx context.Context) (Recording, error) {
	var r Recording
	existing, e := s.List()
	if e != nil {
		return r, e
	}
	if len(existing) >= MaxRecords {
		return r, errors.New("preview recording limit reached")
	}
	var raw [16]byte
	if _, e = rand.Read(raw[:]); e != nil {
		return r, e
	}
	id := hex.EncodeToString(raw[:])
	f, e := os.CreateTemp(s.dir, ".fixture-*.mp4")
	if e != nil {
		return r, e
	}
	tmp := f.Name()
	f.Close()
	defer os.Remove(tmp)
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	// Fixed local generator only. No user-supplied URL, filter, codec or output path.
	cmd := exec.CommandContext(ctx, "ffmpeg", "-hide_banner", "-loglevel", "error", "-nostdin", "-y", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=12", "-t", "4", "-an", "-c:v", "libx264", "-threads", "2", "-pix_fmt", "yuv420p", "-movflags", "+faststart", "-f", "mp4", tmp)
	if e = cmd.Run(); e != nil {
		return r, fmt.Errorf("synthetic encoder failed: %w", e)
	}
	b, e := os.ReadFile(tmp)
	if e != nil {
		return r, e
	}
	if len(b) == 0 || len(b) > MaxMedia {
		return r, errors.New("invalid generated media")
	}
	sum := sha256.Sum256(b)
	r = Recording{id, "synthetic-01", time.Now().UTC(), 4, int64(len(b)), hex.EncodeToString(sum[:]), true}
	if e = syncFile(tmp); e != nil {
		return Recording{}, e
	}
	if e = os.Rename(tmp, filepath.Join(s.dir, id+".mp4")); e != nil {
		return Recording{}, e
	}
	if e = syncDir(s.dir); e != nil {
		return Recording{}, e
	}
	mf, e := os.CreateTemp(s.dir, ".manifest-*")
	if e != nil {
		return Recording{}, e
	}
	defer os.Remove(mf.Name())
	e = json.NewEncoder(mf).Encode(r)
	if e == nil {
		e = mf.Sync()
	}
	closeErr := mf.Close()
	if e == nil {
		e = closeErr
	}
	if e != nil {
		return Recording{}, e
	}
	if e = os.Rename(mf.Name(), filepath.Join(s.dir, id+".json")); e != nil {
		return Recording{}, e
	}
	if e = syncDir(s.dir); e != nil {
		return Recording{}, e
	}
	return r, nil
}
