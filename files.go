package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// rejectDir ist der Unterordner, in den schlechte Bilder mit einem Klick wandern.
const rejectDir = "aussortiert"

func isARW(name string) bool {
	return !strings.HasPrefix(name, ".") && strings.EqualFold(filepath.Ext(name), ".arw")
}

func listARW(dir string) ([]string, error) {
	es, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, e := range es {
		if !e.IsDir() && isARW(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Slice(out, func(i, j int) bool { return strings.ToLower(out[i]) < strings.ToLower(out[j]) })
	return out, nil
}

type subdir struct {
	Path  string `json:"path"`
	Rel   string `json:"rel"`
	Count int    `json:"count"`
	Done  int    `json:"done"`
}

// findSubdirs sucht Unterordner mit ARW-Dateien, mit Zeitlimit für große Platten.
func findSubdirs(root string, limit time.Duration) (out []subdir, complete bool) {
	out, complete = []subdir{}, true
	end := time.Now().Add(limit)
	queue := []string{root}
	for len(queue) > 0 {
		if time.Now().After(end) {
			return out, false
		}
		d := queue[0]
		queue = queue[1:]
		es, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		n := 0
		for _, e := range es {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !strings.EqualFold(e.Name(), rejectDir) {
				queue = append(queue, filepath.Join(d, e.Name()))
			} else if isARW(e.Name()) {
				n++
			}
		}
		if n > 0 && d != root {
			rel, _ := filepath.Rel(root, d)
			out = append(out, subdir{Path: d, Rel: rel, Count: n})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Rel < out[j].Rel })
	return out, true
}

// ---- Gespeicherter Stand (liegt auf dem Mac, nicht auf der SSD) ----

type moved struct{ From, To string }

type session struct {
	Dir      string          `json:"dir"`
	Votes    map[string]bool `json:"votes"` // true = gut
	LastMove []moved         `json:"lastMove,omitempty"`
	Updated  time.Time       `json:"updated"`
}

type store struct {
	mu   sync.Mutex
	base string
}

func (s *store) file(dir string) string {
	h := sha256.Sum256([]byte(dir))
	return filepath.Join(s.base, hex.EncodeToString(h[:8])+".json")
}

func (s *store) read(dir string) (*session, error) {
	x := &session{Dir: dir, Votes: map[string]bool{}}
	b, err := os.ReadFile(s.file(dir))
	if errors.Is(err, os.ErrNotExist) {
		return x, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(b, x); err != nil {
		return nil, fmt.Errorf("gespeicherter Stand ist nicht lesbar (%s): %w", s.file(dir), err)
	}
	if x.Votes == nil {
		x.Votes = map[string]bool{}
	}
	return x, nil
}

func (s *store) get(dir string) (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read(dir)
}

func (s *store) update(dir string, f func(*session)) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	x, err := s.read(dir)
	if err != nil {
		return err
	}
	f(x)
	x.Updated = time.Now()
	b, err := json.Marshal(x)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.base, 0o700); err != nil {
		return err
	}
	tmp := s.file(dir) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.file(dir))
}

func (s *store) recent(n int) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	fs, _ := filepath.Glob(filepath.Join(s.base, "*.json"))
	var xs []session
	for _, f := range fs {
		var x session
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &x) == nil {
			if st, err := os.Stat(x.Dir); err == nil && st.IsDir() {
				xs = append(xs, x)
			}
		}
	}
	sort.Slice(xs, func(i, j int) bool { return xs[i].Updated.After(xs[j].Updated) })
	out := []string{}
	for _, x := range xs {
		if len(out) < n {
			out = append(out, x.Dir)
		}
	}
	return out
}

// ---- Verschieben ----

var companionExt = map[string]bool{".xmp": true, ".jpg": true, ".jpeg": true, ".hif": true, ".heif": true, ".heic": true}

// companions findet zu jeder ARW die Begleitdateien (gleicher Name, JPG/HEIF/XMP).
func companions(dir string, names []string) map[string][]string {
	byStem := map[string]string{}
	for _, n := range names {
		byStem[strings.ToLower(strings.TrimSuffix(n, filepath.Ext(n)))] = n
		byStem[strings.ToLower(n)] = n // DSC1.ARW.xmp
	}
	out := map[string][]string{}
	es, _ := os.ReadDir(dir)
	for _, e := range es {
		ext := filepath.Ext(e.Name())
		if e.IsDir() || strings.HasPrefix(e.Name(), ".") || !companionExt[strings.ToLower(ext)] {
			continue
		}
		if arw, ok := byStem[strings.ToLower(strings.TrimSuffix(e.Name(), ext))]; ok {
			out[arw] = append(out[arw], e.Name())
		}
	}
	return out
}

func exists(p string) bool { _, err := os.Lstat(p); return err == nil }

// freeStem sucht einen Namen, bei dem weder ARW noch Begleitdateien etwas überschreiben.
func freeStem(dest string, files []string, stem string) func(string) string {
	for i := 1; ; i++ {
		name := func(f string) string {
			if i == 1 {
				return f
			}
			return fmt.Sprintf("%s (%d)%s", f[:len(stem)], i, f[len(stem):])
		}
		free := true
		for _, f := range files {
			free = free && !exists(filepath.Join(dest, name(f)))
		}
		if free {
			return name
		}
	}
}

var renameFile = os.Rename // in Tests ersetzbar

// moveFile überschreibt nie. Auf ein anderes Laufwerk wird kopiert, geprüft
// und erst dann das Original entfernt.
func moveFile(from, to string) error {
	if exists(to) {
		return fmt.Errorf("%s gibt es schon", to)
	}
	err := renameFile(from, to)
	if err == nil || !errors.Is(err, syscall.EXDEV) {
		return err
	}
	st, err := os.Stat(from)
	if err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	part := to + ".teil"
	out, err := os.OpenFile(part, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	fail := func(err error) error { out.Close(); os.Remove(part); return err }
	h1, h2 := sha256.New(), sha256.New()
	if _, err := io.Copy(io.MultiWriter(out, h1), in); err != nil {
		return fail(err)
	}
	if err := out.Sync(); err != nil {
		return fail(err)
	}
	if _, err := out.Seek(0, 0); err != nil {
		return fail(err)
	}
	if _, err := io.Copy(h2, out); err != nil {
		return fail(err)
	}
	if string(h1.Sum(nil)) != string(h2.Sum(nil)) {
		return fail(errors.New("Kopie stimmt nicht mit dem Original überein"))
	}
	if err := out.Close(); err != nil {
		return fail(err)
	}
	os.Chtimes(part, st.ModTime(), st.ModTime())
	if exists(to) {
		os.Remove(part)
		return fmt.Errorf("%s gibt es schon", to)
	}
	if err := os.Rename(part, to); err != nil {
		os.Remove(part)
		return err
	}
	return os.Remove(from)
}

// moveGroup verschiebt eine ARW samt Begleitern: ganz oder gar nicht.
func moveGroup(dir, dest, arw string, extra []string) ([]moved, error) {
	files := append([]string{arw}, extra...)
	name := freeStem(dest, files, strings.TrimSuffix(arw, filepath.Ext(arw)))
	var done []moved
	for _, f := range files {
		m := moved{filepath.Join(dir, f), filepath.Join(dest, name(f))}
		if err := moveFile(m.From, m.To); err != nil {
			for i := len(done) - 1; i >= 0; i-- {
				if e := moveFile(done[i].To, done[i].From); e != nil {
					err = fmt.Errorf("%w; %s liegt jetzt unter %s", err, filepath.Base(done[i].From), done[i].To)
				}
			}
			return nil, err
		}
		done = append(done, m)
	}
	return done, nil
}
