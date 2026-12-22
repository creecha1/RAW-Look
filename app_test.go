package main

import (
	"bytes"
	"context"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"
	"time"
)

// ARW_SAMPLES zeigt auf einen Ordner mit echten ARW-Dateien.
func TestEchteDateien(t *testing.T) {
	dir := os.Getenv("ARW_SAMPLES")
	if dir == "" {
		t.Skip("ARW_SAMPLES nicht gesetzt")
	}
	names, err := listARW(dir)
	if err != nil || len(names) == 0 {
		t.Fatal(err, len(names))
	}
	for _, n := range names {
		p := filepath.Join(dir, n)
		i, err := readRaw(p)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		b, err := readJPEG(p, i.Medium, i.Orientation)
		if err != nil {
			t.Fatal(err)
		}
		im, err := jpeg.Decode(bytes.NewReader(b))
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		if im.Bounds().Dx() != i.Medium.W {
			t.Errorf("%s: Breite", n)
		}
		t.Logf("%s: %dx%d dreh=%d mittel=%dx%d groß=%dx%d voll=%v ISO%d %s f/%.1f %.0fmm fokus=%v", n, i.W, i.H, i.Orientation, i.Medium.W, i.Medium.H, i.Large.W, i.Large.H, i.HasFull(), i.ISO, i.Shutter, i.Aperture, i.Focal, i.Focus)
	}
}

func TestKaputteDatei(t *testing.T) {
	for _, b := range [][]byte{nil, []byte("II*\x00"), []byte("II*\x00\xff\xff\xff\xff"), []byte("II*\x00\x08\x00\x00\x00\xff\xff"), bytes.Repeat([]byte{0}, 100)} {
		if _, err := parseRaw(bytes.NewReader(b)); err == nil {
			t.Errorf("%q wurde akzeptiert", b)
		}
	}
}

func write(t *testing.T, dir string, files ...string) {
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(dir+f), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func content(t *testing.T, p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestListeUndBegleiter(t *testing.T) {
	d := t.TempDir()
	write(t, d, "b.ARW", "a.arw", "._a.arw", "a.JPG", "a.xmp", "b.ARW.xmp", "ab.jpg", "c.txt")
	n, _ := listARW(d)
	if len(n) != 2 || n[0] != "a.arw" {
		t.Fatal(n)
	}
	c := companions(d, n)
	if len(c["a.arw"]) != 2 || len(c["b.ARW"]) != 1 {
		t.Fatal(c)
	}
}

func TestVerschiebenUeberschreibtNie(t *testing.T) {
	a, z := t.TempDir(), t.TempDir()
	write(t, a, "x.ARW", "x.JPG")
	write(t, z, "x.JPG")
	m, err := moveGroup(a, z, "x.ARW", []string{"x.JPG"})
	if err != nil || len(m) != 2 {
		t.Fatal(m, err)
	}
	if content(t, filepath.Join(z, "x.JPG")) != z+"x.JPG" || content(t, filepath.Join(z, "x (2).JPG")) != a+"x.JPG" || content(t, filepath.Join(z, "x (2).ARW")) != a+"x.ARW" {
		t.Fatal("Inhalt falsch")
	}
}

func TestAnderesLaufwerk(t *testing.T) {
	old := renameFile
	renameFile = func(a, b string) error { return &os.LinkError{Op: "rename", Old: a, New: b, Err: syscall.EXDEV} }
	defer func() { renameFile = old }()
	a, z := t.TempDir(), t.TempDir()
	write(t, a, "x.ARW")
	st, _ := os.Stat(filepath.Join(a, "x.ARW"))
	if err := moveFile(filepath.Join(a, "x.ARW"), filepath.Join(z, "x.ARW")); err != nil {
		t.Fatal(err)
	}
	st2, _ := os.Stat(filepath.Join(z, "x.ARW"))
	if exists(filepath.Join(a, "x.ARW")) || content(t, filepath.Join(z, "x.ARW")) != a+"x.ARW" || !st.ModTime().Equal(st2.ModTime()) || exists(filepath.Join(z, "x.ARW.teil")) {
		t.Fatal("Kopie falsch")
	}
}

func TestFehlerLaesstAllesLiegen(t *testing.T) {
	a, z := t.TempDir(), t.TempDir()
	write(t, a, "x.ARW")
	if _, err := moveGroup(a, z, "x.ARW", []string{"x.JPG"}); err == nil {
		t.Fatal("Fehler erwartet")
	}
	if !exists(filepath.Join(a, "x.ARW")) || exists(filepath.Join(z, "x.ARW")) {
		t.Fatal("ARW wurde nicht zurückgelegt")
	}
}

// Prüft auf dem Mac, dass das eingebaute sips die ARW voll auflöst und richtig dreht.
func TestEntwickelnAufDemMac(t *testing.T) {
	dir := os.Getenv("ARW_SAMPLES")
	if dir == "" || runtime.GOOS != "darwin" {
		t.Skip("nur auf dem Mac mit ARW_SAMPLES")
	}
	names, err := listARW(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := newServer(t.TempDir(), t.TempDir(), "/usr/bin/sips")
	for _, n := range names {
		p := filepath.Join(dir, n)
		i, err := readRaw(p)
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		b, err := s.develop(context.Background(), p, i)
		if err != nil {
			t.Errorf("%s: %v", n, err)
			continue
		}
		w, h, ok := jpegSize(bytes.NewReader(b), 0, int64(len(b)))
		injected := bytes.HasPrefix(b[4:], []byte("\x00\x22Exif"))
		t.Logf("%s: %dx%d in %v, Drehung ergänzt: %v", n, w, h, time.Since(start), injected)
		if !ok || max(w, h) < i.W*95/100 {
			t.Errorf("%s: nicht in voller Größe", n)
		}
		if i.Orientation >= 5 && w > h && !injected {
			t.Errorf("%s: falsch gedreht", n)
		}
	}
}

func TestAlterStandWirdUebernommen(t *testing.T) {
	base := t.TempDir()
	old := store{base: filepath.Join(base, "ARW Sichter")}
	if err := old.update("/fotos", func(x *session) { x.Votes["a.ARW"] = true }); err != nil {
		t.Fatal(err)
	}
	neu := store{base: dataDir(base)}
	x, err := neu.get("/fotos")
	if err != nil || !x.Votes["a.ARW"] || filepath.Base(neu.base) != "RAW-Look" {
		t.Fatal(x, err)
	}
}
