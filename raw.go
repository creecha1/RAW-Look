package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// ARW ist ein TIFF. Die Kamera legt fertige JPEGs hinein; wir lesen nur diese
// Abschnitte und nie die ganze Datei.

type jpegRef struct {
	Off, Len int64
	W, H     int
}

type rawInfo struct {
	W, H        int // Bildgröße der Aufnahme, ungedreht
	Orientation int
	Thumb       jpegRef // winzig, für den Filmstreifen
	Medium      jpegRef // schnell, zum Durchblättern
	Large       jpegRef // größtes eingebettetes JPEG
	ISO         int
	Shutter     string
	Aperture    float64
	Focal       float64
	Date, Model string
	Focus       [2]float64 // 0..1, ungedreht; {-1,-1} = unbekannt
}

// HasFull: das eingebettete JPEG reicht für die Schärfeprüfung bei 100 %.
func (r *rawInfo) HasFull() bool { return r.W > 0 && r.Large.W*100 >= r.W*95 }

type entry struct {
	typ   uint16
	count uint32
	val   [4]byte
}

type tiff struct {
	r  io.ReaderAt
	bo binary.ByteOrder
}

var typeSize = map[uint16]int64{1: 1, 2: 1, 3: 2, 4: 4, 5: 8, 6: 1, 7: 1, 8: 2, 9: 4, 10: 8, 13: 4}

func (t *tiff) ifd(off int64) (map[uint16]entry, int64, error) {
	var h [2]byte
	if _, err := t.r.ReadAt(h[:], off); err != nil {
		return nil, 0, err
	}
	n := int(t.bo.Uint16(h[:]))
	if n == 0 || n > 1000 {
		return nil, 0, errors.New("ungültiges Verzeichnis")
	}
	b := make([]byte, n*12+4)
	if k, err := t.r.ReadAt(b, off+2); err != nil && k < n*12 {
		return nil, 0, err
	}
	m := make(map[uint16]entry, n)
	for i := 0; i < n; i++ {
		e := b[i*12:]
		x := entry{typ: t.bo.Uint16(e[2:]), count: t.bo.Uint32(e[4:])}
		copy(x.val[:], e[8:12])
		m[t.bo.Uint16(e)] = x
	}
	return m, int64(t.bo.Uint32(b[n*12:])), nil
}

func (t *tiff) data(e entry) []byte {
	size := typeSize[e.typ] * int64(e.count)
	if size <= 0 || size > 1<<16 {
		return nil
	}
	if size <= 4 {
		return e.val[:size]
	}
	b := make([]byte, size)
	if _, err := t.r.ReadAt(b, int64(t.bo.Uint32(e.val[:]))); err != nil {
		return nil
	}
	return b
}

func (t *tiff) ints(e entry) []int64 {
	b := t.data(e)
	var out []int64
	switch e.typ {
	case 3:
		for ; len(b) >= 2; b = b[2:] {
			out = append(out, int64(t.bo.Uint16(b)))
		}
	case 4, 13:
		for ; len(b) >= 4; b = b[4:] {
			out = append(out, int64(t.bo.Uint32(b)))
		}
	}
	return out
}

func (t *tiff) int(m map[uint16]entry, tag uint16) int64 {
	if v := t.ints(m[tag]); len(v) > 0 {
		return v[0]
	}
	return 0
}

func (t *tiff) rat(m map[uint16]entry, tag uint16) (float64, float64) {
	b := t.data(m[tag])
	if len(b) < 8 {
		return 0, 1
	}
	d := float64(t.bo.Uint32(b[4:]))
	if d == 0 {
		return 0, 1
	}
	return float64(t.bo.Uint32(b)), d
}

func (t *tiff) str(m map[uint16]entry, tag uint16) string {
	return strings.TrimSpace(strings.TrimRight(string(t.data(m[tag])), "\x00"))
}

func parseRaw(r io.ReaderAt) (*rawInfo, error) {
	var h [8]byte
	if _, err := r.ReadAt(h[:], 0); err != nil {
		return nil, err
	}
	t := &tiff{r: r}
	switch string(h[:4]) {
	case "II*\x00":
		t.bo = binary.LittleEndian
	case "MM\x00*":
		t.bo = binary.BigEndian
	default:
		return nil, errors.New("keine ARW-Datei")
	}
	info := &rawInfo{Orientation: 1, Focus: [2]float64{-1, -1}}
	var jpegs []jpegRef
	collect := func(m map[uint16]entry) {
		if o, l := t.int(m, 0x201), t.int(m, 0x202); o > 0 && l > 0 {
			if w, hh, ok := jpegSize(r, o, l); ok {
				jpegs = append(jpegs, jpegRef{o, l, w, hh})
			}
		}
	}
	off := int64(t.bo.Uint32(h[4:]))
	first := true
	for i := 0; off > 0 && i < 8; i++ {
		m, next, err := t.ifd(off)
		if err != nil {
			if first {
				return nil, err
			}
			break
		}
		collect(m)
		for _, s := range t.ints(m[0x14a]) {
			if sm, _, err := t.ifd(s); err == nil {
				collect(sm)
				if info.W == 0 {
					info.W, info.H = int(t.int(sm, 0x100)), int(t.int(sm, 0x101))
				}
			}
		}
		if first {
			first = false
			if o := int(t.int(m, 0x112)); o >= 1 && o <= 8 {
				info.Orientation = o
			}
			info.Model = t.str(m, 0x110)
			if x := t.int(m, 0x8769); x > 0 {
				if em, _, err := t.ifd(x); err == nil {
					t.exif(em, info)
				}
			}
		}
		off = next
	}
	for _, j := range jpegs {
		if j.W > info.Large.W {
			info.Large = j
		}
	}
	info.Medium, info.Thumb = info.Large, info.Large
	for _, j := range jpegs {
		if j.W >= 100 && j.W < info.Thumb.W {
			info.Thumb = j
		}
		if j.W >= 1000 && j.W < info.Medium.W {
			info.Medium = j
		}
	}
	if info.Large.Len == 0 {
		return info, errors.New("keine Vorschau in der Datei gefunden")
	}
	if info.W == 0 {
		info.W, info.H = info.Large.W, info.Large.H
	}
	return info, nil
}

func (t *tiff) exif(m map[uint16]entry, info *rawInfo) {
	if w, h := t.int(m, 0xa002), t.int(m, 0xa003); w > 0 && h > 0 {
		info.W, info.H = int(w), int(h)
	}
	info.ISO = int(t.int(m, 0x8827))
	if n, d := t.rat(m, 0x829a); n > 0 {
		if n/d >= 0.3 {
			info.Shutter = fmt.Sprintf("%.3g s", n/d)
		} else {
			info.Shutter = fmt.Sprintf("1/%.0f s", d/n)
		}
	}
	n, d := t.rat(m, 0x829d)
	info.Aperture = n / d
	n, d = t.rat(m, 0x920a)
	info.Focal = n / d
	info.Date = t.str(m, 0x9003)

	// Sony-MakerNote: FocusLocation = Breite, Höhe, x, y
	mn, ok := m[0x927c]
	if !ok || mn.count < 16 {
		return
	}
	o := int64(t.bo.Uint32(mn.val[:]))
	var sig [4]byte
	if _, err := t.r.ReadAt(sig[:], o); err != nil {
		return
	}
	if string(sig[:]) == "SONY" {
		o += 12
	}
	if sm, _, err := t.ifd(o); err == nil {
		if f := t.ints(sm[0x2027]); len(f) == 4 && f[0] > 0 && f[1] > 0 && f[2] > 0 && f[3] > 0 && f[2] < f[0] && f[3] < f[1] {
			info.Focus = [2]float64{float64(f[2]) / float64(f[0]), float64(f[3]) / float64(f[1])}
		}
	}
}

// jpegSize liest nur die Marker bis zum Bildkopf.
func jpegSize(r io.ReaderAt, off, length int64) (w, h int, ok bool) {
	var b [9]byte
	if _, err := r.ReadAt(b[:2], off); err != nil || b[0] != 0xff || b[1] != 0xd8 {
		return
	}
	for p := int64(2); p+9 < length; {
		if _, err := r.ReadAt(b[:], off+p); err != nil || b[0] != 0xff {
			return
		}
		if b[1] == 0xff {
			p++
			continue
		}
		if b[1] >= 0xc0 && b[1] <= 0xc2 {
			return int(binary.BigEndian.Uint16(b[7:])), int(binary.BigEndian.Uint16(b[5:])), true
		}
		if b[1] == 0xc3 || b[1] == 0xda {
			return
		}
		p += 2 + int64(binary.BigEndian.Uint16(b[2:]))
	}
	return
}

// withOrientation ersetzt die EXIF-Daten des JPEGs durch die Drehung der ARW,
// damit der Browser das Bild richtig herum zeigt.
func withOrientation(j []byte, orientation int) []byte {
	if len(j) < 4 || j[0] != 0xff || j[1] != 0xd8 {
		return j
	}
	exif := []byte("\xff\xe1\x00\x22Exif\x00\x00MM\x00*\x00\x00\x00\x08\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x00\x00\x00\x00\x00\x00\x00")
	exif[29] = byte(orientation)
	out := make([]byte, 0, len(j)+len(exif))
	out = append(append(out, 0xff, 0xd8), exif...)
	p := 2
	for p+4 <= len(j) && j[p] == 0xff && j[p+1] >= 0xe0 && j[p+1] <= 0xef {
		n := 2 + int(binary.BigEndian.Uint16(j[p+2:]))
		if p+n > len(j) {
			break
		}
		if !(j[p+1] == 0xe1 && bytes.HasPrefix(j[p+4:], []byte("Exif"))) {
			out = append(out, j[p:p+n]...)
		}
		p += n
	}
	return append(out, j[p:]...)
}

func readRaw(path string) (*rawInfo, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return parseRaw(f)
}

func readJPEG(path string, ref jpegRef, orientation int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, ref.Len)
	if n, err := f.ReadAt(b, ref.Off); err != nil && !(err == io.EOF && int64(n) == ref.Len) {
		return nil, err
	}
	return withOrientation(b, orientation), nil
}

// rotatePoint rechnet einen Punkt (0..1) in das gedrehte Bild um.
func rotatePoint(p [2]float64, o int) [2]float64 {
	if p[0] < 0 {
		return p
	}
	switch o {
	case 3:
		return [2]float64{1 - p[0], 1 - p[1]}
	case 6:
		return [2]float64{1 - p[1], p[0]}
	case 8:
		return [2]float64{p[1], 1 - p[0]}
	}
	return p
}
