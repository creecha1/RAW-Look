// RAW-Look: Sony-RAWs ordnerweise in gut und schlecht sortieren.
package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

//go:embed ui.html
var ui []byte

type server struct {
	token, host string
	store       *store
	cache       string
	sips        string

	mu     sync.Mutex
	open   map[string]map[string]bool // geöffnete Ordner -> Dateinamen
	infos  map[string]*rawInfo
	render map[string]*sync.Mutex
	slots  chan struct{}
	moveMu sync.Mutex

	clients atomic.Int32
	busy    atomic.Int32
	left    chan struct{}
}

func newServer(base, cache, sips string) *server {
	b := make([]byte, 16)
	rand.Read(b)
	return &server{token: hex.EncodeToString(b), store: &store{base: base}, cache: cache, sips: sips,
		open: map[string]map[string]bool{}, infos: map[string]*rawInfo{}, render: map[string]*sync.Mutex{},
		slots: make(chan struct{}, 2), left: make(chan struct{}, 1)}
}

func fail(w http.ResponseWriter, code int, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]string{"error": err.Error()})
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func body[T any](w http.ResponseWriter, r *http.Request) (v T, ok bool) {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&v); err != nil {
		fail(w, 400, err)
		return v, false
	}
	return v, true
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(ui)
	})
	mux.HandleFunc("GET /api/alive", s.alive)
	mux.HandleFunc("GET /api/recent", s.recent)
	mux.HandleFunc("POST /api/pick", s.pick)
	mux.HandleFunc("POST /api/open", s.openDir)
	mux.HandleFunc("GET /api/subdirs", s.subdirs)
	mux.HandleFunc("GET /api/meta", s.meta)
	mux.HandleFunc("GET /api/img", s.img)
	mux.HandleFunc("POST /api/vote", s.vote)
	mux.HandleFunc("GET /api/extras", s.extras)
	mux.HandleFunc("POST /api/move", s.move)
	mux.HandleFunc("POST /api/undo", s.undo)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Nur unser eigenes Fenster darf an die Dateien.
		if (s.host != "" && r.Host != s.host) || r.URL.Query().Get("k") != s.token {
			http.Error(w, "Kein Zugriff", 403)
			return
		}
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

// alive bleibt offen, solange das Fenster offen ist. Danach beendet sich die App.
func (s *server) alive(w http.ResponseWriter, r *http.Request) {
	s.clients.Add(1)
	w.Header().Set("Content-Type", "text/event-stream")
	fmt.Fprint(w, ": ok\n\n")
	w.(http.Flusher).Flush()
	<-r.Context().Done()
	s.clients.Add(-1)
	select {
	case s.left <- struct{}{}:
	default:
	}
}

type recentDir struct {
	Dir   string `json:"dir"`
	Cover string `json:"cover"`
	Total int    `json:"total"`
	Good  int    `json:"good"`
	Bad   int    `json:"bad"`
}

func (s *server) recent(w http.ResponseWriter, r *http.Request) {
	out := []recentDir{}
	for _, dir := range s.store.recent(8) {
		names, err := s.load(dir)
		if err != nil {
			continue
		}
		x, err := s.store.get(dir)
		if err != nil {
			continue
		}
		d := recentDir{Dir: dir, Total: len(names)}
		for _, n := range names {
			good, voted := x.Votes[n]
			if voted && good {
				d.Good++
			} else if voted {
				d.Bad++
			}
			if d.Cover == "" && (good || !voted) {
				d.Cover = n
			}
		}
		if d.Cover == "" && len(names) > 0 {
			d.Cover = names[0]
		}
		out = append(out, d)
	}
	reply(w, out)
}

// load liest den Ordner und gibt seine Bilder für das Fenster frei.
func (s *server) load(dir string) ([]string, error) {
	names, err := listARW(dir)
	if err != nil {
		return nil, err
	}
	set := make(map[string]bool, len(names))
	for _, n := range names {
		set[n] = true
	}
	s.mu.Lock()
	s.open[dir] = set
	s.mu.Unlock()
	return names, nil
}

func (s *server) pick(w http.ResponseWriter, r *http.Request) {
	in, ok := body[struct{ Prompt string }](w, r)
	if !ok {
		return
	}
	s.busy.Add(1)
	defer s.busy.Add(-1)
	if runtime.GOOS != "darwin" {
		fail(w, 501, errors.New("Ordnerdialog gibt es nur auf dem Mac"))
		return
	}
	out, err := exec.Command("/usr/bin/osascript",
		"-e", "on run argv", "-e", "activate",
		"-e", "return POSIX path of (choose folder with prompt (item 1 of argv))", "-e", "end run", in.Prompt).CombinedOutput()
	if err != nil {
		if strings.Contains(string(out), "-128") {
			reply(w, map[string]string{"path": ""})
			return
		}
		fail(w, 500, fmt.Errorf("Ordnerdialog ging nicht auf: %s", strings.TrimSpace(string(out))))
		return
	}
	reply(w, map[string]string{"path": strings.TrimRight(string(out), "\r\n")})
}

func (s *server) openDir(w http.ResponseWriter, r *http.Request) {
	in, ok := body[struct{ Path string }](w, r)
	if !ok {
		return
	}
	dir := filepath.Clean(in.Path)
	if !filepath.IsAbs(dir) {
		fail(w, 400, errors.New("Bitte den vollständigen Pfad angeben, zum Beispiel /Volumes/SSD/Fotos"))
		return
	}
	names, err := s.load(dir)
	if err != nil {
		fail(w, 400, fmt.Errorf("Ordner lässt sich nicht öffnen: %w", err))
		return
	}
	sess, err := s.store.get(dir)
	if err != nil {
		fail(w, 500, err)
		return
	}
	votes := map[string]bool{}
	for _, n := range names {
		if v, ok := sess.Votes[n]; ok {
			votes[n] = v
		}
	}
	reply(w, map[string]any{"dir": dir, "files": names, "votes": votes, "canUndo": len(sess.LastMove) > 0})
}

func (s *server) subdirs(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("d")
	s.mu.Lock()
	_, ok := s.open[dir]
	s.mu.Unlock()
	if !ok {
		fail(w, 404, errors.New("Ordner ist nicht geöffnet"))
		return
	}
	subs, complete := findSubdirs(dir, 5*time.Second)
	for i := range subs {
		if x, err := s.store.get(subs[i].Path); err == nil && len(x.Votes) > 0 {
			if names, err := listARW(subs[i].Path); err == nil {
				for _, n := range names {
					if _, ok := x.Votes[n]; ok {
						subs[i].Done++
					}
				}
			}
		}
	}
	reply(w, map[string]any{"dirs": subs, "complete": complete})
}

func (s *server) known(dir, name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open[dir][name]
}

func (s *server) photo(w http.ResponseWriter, r *http.Request) (string, *rawInfo, bool) {
	q := r.URL.Query()
	if !s.known(q.Get("d"), q.Get("n")) {
		fail(w, 404, errors.New("Bild gehört nicht zum geöffneten Ordner"))
		return "", nil, false
	}
	p := filepath.Join(q.Get("d"), q.Get("n"))
	s.mu.Lock()
	info := s.infos[p]
	s.mu.Unlock()
	if info == nil {
		var err error
		if info, err = readRaw(p); err != nil {
			fail(w, 422, fmt.Errorf("Bild nicht lesbar: %w", err))
			return "", nil, false
		}
		s.mu.Lock()
		s.infos[p] = info
		s.mu.Unlock()
	}
	return p, info, true
}

func (s *server) meta(w http.ResponseWriter, r *http.Request) {
	_, i, ok := s.photo(w, r)
	if !ok {
		return
	}
	wd, h := i.W, i.H
	if i.Orientation >= 5 {
		wd, h = h, wd
	}
	reply(w, map[string]any{"w": wd, "h": h, "full": i.HasFull(), "iso": i.ISO, "shutter": i.Shutter,
		"f": i.Aperture, "mm": i.Focal, "date": i.Date, "model": i.Model, "focus": rotatePoint(i.Focus, i.Orientation)})
}

func (s *server) img(w http.ResponseWriter, r *http.Request) {
	p, info, ok := s.photo(w, r)
	if !ok {
		return
	}
	var b []byte
	var err error
	switch {
	case r.URL.Query().Get("s") == "t":
		b, err = readJPEG(p, info.Thumb, info.Orientation)
	case r.URL.Query().Get("s") == "m":
		b, err = readJPEG(p, info.Medium, info.Orientation)
	case info.HasFull():
		b, err = readJPEG(p, info.Large, info.Orientation)
	default:
		b, err = s.develop(r.Context(), p, info)
	}
	if err != nil {
		fail(w, 500, err)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Header().Set("Content-Length", fmt.Sprint(len(b)))
	w.Write(b)
}

// develop entwickelt das RAW in voller Größe mit dem in macOS eingebauten sips.
// Nötig bei Kameras, die nur eine kleine Vorschau einbetten (z. B. A7 III).
func (s *server) develop(ctx context.Context, p string, info *rawInfo) ([]byte, error) {
	if s.sips == "" {
		return nil, errors.New("Volle Auflösung gibt es für diese Kamera nur auf dem Mac")
	}
	h := sha256.Sum256([]byte(p))
	key := hex.EncodeToString(h[:10])
	s.mu.Lock()
	lock := s.render[key]
	if lock == nil {
		lock = &sync.Mutex{}
		s.render[key] = lock
	}
	s.mu.Unlock()
	lock.Lock()
	defer lock.Unlock()
	out := filepath.Join(s.cache, key+".jpg")
	if !exists(out) {
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		case <-ctx.Done():
			return nil, ctx.Err()
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		tmp := filepath.Join(s.cache, key+"-neu.jpg")
		c, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		if msg, err := exec.CommandContext(c, s.sips, "-s", "format", "jpeg", "-s", "formatOptions", "90", p, "--out", tmp).CombinedOutput(); err != nil {
			return nil, fmt.Errorf("macOS konnte das RAW nicht entwickeln: %s", strings.TrimSpace(string(msg)))
		}
		if err := os.Rename(tmp, out); err != nil {
			return nil, errors.New("macOS konnte dieses RAW nicht entwickeln")
		}
		s.trimCache(80)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		return nil, err
	}
	return fixRendered(b, info.Orientation), nil
}

// fixRendered ergänzt die Drehung nur, wenn das Ergebnis noch ungedreht ist.
func fixRendered(b []byte, orientation int) []byte {
	if orientation < 5 {
		return b
	}
	w, h, ok := jpegSize(strings.NewReader(string(b)), 0, int64(len(b)))
	if ok && w > h {
		return withOrientation(b, orientation)
	}
	return b
}

func (s *server) trimCache(max int) {
	fs, _ := filepath.Glob(filepath.Join(s.cache, "*.jpg"))
	for len(fs) > max {
		old, oldT := 0, time.Now()
		for i, f := range fs {
			if st, err := os.Stat(f); err == nil && st.ModTime().Before(oldT) {
				old, oldT = i, st.ModTime()
			}
		}
		os.Remove(fs[old])
		fs = append(fs[:old], fs[old+1:]...)
	}
}

func (s *server) vote(w http.ResponseWriter, r *http.Request) {
	in, ok := body[struct {
		Dir, Name string
		Good      *bool // null = offen
	}](w, r)
	if !ok {
		return
	}
	if !s.known(in.Dir, in.Name) {
		fail(w, 404, errors.New("Bild gehört nicht zum geöffneten Ordner"))
		return
	}
	err := s.store.update(in.Dir, func(x *session) {
		if in.Good == nil {
			delete(x.Votes, in.Name)
		} else {
			x.Votes[in.Name] = *in.Good
		}
	})
	if err != nil {
		fail(w, 500, err)
		return
	}
	reply(w, true)
}

func (s *server) bad(dir string) ([]string, error) {
	x, err := s.store.get(dir)
	if err != nil {
		return nil, err
	}
	names, err := listARW(dir)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, n := range names {
		if good, ok := x.Votes[n]; ok && !good {
			out = append(out, n)
		}
	}
	return out, nil
}

func (s *server) extras(w http.ResponseWriter, r *http.Request) {
	dir := r.URL.Query().Get("d")
	bad, err := s.bad(dir)
	if err != nil {
		fail(w, 500, err)
		return
	}
	n := 0
	for _, c := range companions(dir, bad) {
		n += len(c)
	}
	reply(w, map[string]int{"count": n})
}

// stream schickt den Fortschritt zeilenweise.
func stream(w http.ResponseWriter) func(any) {
	w.Header().Set("Content-Type", "application/x-ndjson")
	return func(v any) {
		json.NewEncoder(w).Encode(v)
		w.(http.Flusher).Flush()
	}
}

func (s *server) move(w http.ResponseWriter, r *http.Request) {
	in, ok := body[struct {
		Dir, Dest string // Dest leer = Unterordner "aussortiert"
		Extras    bool
	}](w, r)
	if !ok {
		return
	}
	s.busy.Add(1)
	defer s.busy.Add(-1)
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	s.mu.Lock()
	_, opened := s.open[in.Dir]
	s.mu.Unlock()
	if !opened {
		fail(w, 404, errors.New("Ordner ist nicht geöffnet"))
		return
	}
	a, errA := os.Stat(in.Dir)
	dest := filepath.Clean(in.Dest)
	if in.Dest == "" && errA == nil {
		dest = filepath.Join(in.Dir, rejectDir)
		if err := os.Mkdir(dest, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			fail(w, 500, fmt.Errorf("Unterordner „%s“ lässt sich nicht anlegen: %w", rejectDir, err))
			return
		}
		defer os.Remove(dest) // gelingt nur, wenn er leer geblieben ist
	}
	b, errB := os.Stat(dest)
	switch {
	case errA != nil:
		fail(w, 400, fmt.Errorf("Fotoordner ist nicht erreichbar: %w", errA))
		return
	case !filepath.IsAbs(dest) || errB != nil || !b.IsDir():
		fail(w, 400, errors.New("Zielordner nicht gefunden. Bitte einen vorhandenen Ordner wählen."))
		return
	case os.SameFile(a, b):
		fail(w, 400, errors.New("Das ist der Fotoordner selbst. Bitte einen anderen Zielordner wählen."))
		return
	}
	bad, err := s.bad(in.Dir)
	if err != nil {
		fail(w, 500, err)
		return
	}
	var extra map[string][]string
	if in.Extras {
		extra = companions(in.Dir, bad)
	}
	send := stream(w)
	all := []moved{}
	count := 0
	var failed []string
	for i, n := range bad {
		m, err := moveGroup(in.Dir, dest, n, extra[n])
		if err != nil {
			failed = append(failed, n+": "+err.Error())
		} else {
			all = append(all, m...)
			count++
			// Nach jedem Bild sichern, damit Rückgängig auch nach einem Abbruch geht.
			if err := s.store.update(in.Dir, func(x *session) { delete(x.Votes, n); x.LastMove = all }); err != nil {
				failed = append(failed, "Stand nicht gespeichert: "+err.Error())
				break
			}
		}
		send(map[string]int{"done": i + 1, "total": len(bad)})
	}
	send(map[string]any{"finished": true, "moved": count, "failed": failed})
}

func (s *server) undo(w http.ResponseWriter, r *http.Request) {
	in, ok := body[struct{ Dir string }](w, r)
	if !ok {
		return
	}
	s.busy.Add(1)
	defer s.busy.Add(-1)
	s.moveMu.Lock()
	defer s.moveMu.Unlock()
	x, err := s.store.get(in.Dir)
	if err != nil {
		fail(w, 500, err)
		return
	}
	send := stream(w)
	rest := []moved{}
	var back, failed []string
	for i, m := range x.LastMove {
		if err := moveFile(m.To, m.From); err != nil {
			rest = append(rest, m)
			failed = append(failed, filepath.Base(m.From)+": "+err.Error())
		} else if isARW(m.From) {
			back = append(back, filepath.Base(m.From))
		}
		send(map[string]int{"done": i + 1, "total": len(x.LastMove)})
	}
	if err := s.store.update(in.Dir, func(x *session) {
		x.LastMove = rest
		for _, n := range back {
			x.Votes[n] = false
		}
	}); err != nil {
		failed = append(failed, err.Error())
	}
	os.Remove(filepath.Join(in.Dir, rejectDir)) // nur falls jetzt leer
	send(map[string]any{"finished": true, "moved": len(back), "failed": failed})
}

// openWindow nutzt bevorzugt ein eigenes App-Fenster ohne Browserleiste.
func openWindow(url string) error {
	home, _ := os.UserHomeDir()
	for _, app := range []string{"Google Chrome", "Microsoft Edge", "Brave Browser", "Chromium"} {
		for _, dir := range []string{"/Applications", filepath.Join(home, "Applications")} {
			p := filepath.Join(dir, app+".app")
			if exists(p) && exec.Command("/usr/bin/open", "-na", p, "--args", "--app="+url).Run() == nil {
				return nil
			}
		}
	}
	return exec.Command("/usr/bin/open", url).Run()
}

// dataDir übernimmt den Stand aus der Zeit, als die App noch "ARW Sichter" hieß.
func dataDir(base string) string {
	dir, old := filepath.Join(base, "RAW-Look"), filepath.Join(base, "ARW Sichter")
	if !exists(dir) && exists(old) {
		if err := os.Rename(old, dir); err != nil {
			log.Print("Alter Stand nicht übernommen: ", err)
		}
	}
	return dir
}

func main() {
	port := flag.Int("port", 0, "Port (0 = frei)")
	noOpen := flag.Bool("no-open", false, "kein Fenster öffnen")
	data := flag.String("data", "", "Ordner für den gespeicherten Stand")
	flag.Parse()

	if *data == "" {
		c, err := os.UserConfigDir()
		if err != nil {
			log.Fatal(err)
		}
		*data = dataDir(c)
	}
	cache, err := os.MkdirTemp("", "raw-look-")
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(cache)
	sips := os.Getenv("ARW_SIPS")
	if sips == "" && runtime.GOOS == "darwin" {
		sips = "/usr/bin/sips"
	}
	s := newServer(*data, cache, sips)
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		log.Fatal(err)
	}
	s.host = ln.Addr().String()
	url := "http://" + s.host + "/?k=" + s.token
	go func() { log.Fatal(http.Serve(ln, s.handler())) }()
	fmt.Println(url)
	if !*noOpen {
		if err := openWindow(url); err != nil {
			log.Print("Fenster ging nicht auf: ", err)
		}
	}
	wait := 2 * time.Minute // Zeit, bis das Fenster zum ersten Mal da ist
	for {
		select {
		case <-s.left:
		case <-time.After(wait):
		}
		wait = 3 * time.Second // reicht für ein Neuladen
		time.Sleep(wait)
		if s.clients.Load() == 0 && s.busy.Load() == 0 {
			return
		}
		wait = time.Minute
	}
}
