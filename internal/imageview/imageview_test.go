package imageview

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"os"
	"strings"
	"testing"
)

func TestPlan(t *testing.T) {
	// Below (8 x 40), at the right (30 x 20) of the text.
	r := Request{Rooms: []Room{{Rows: 8, Cols: 40}, {Rows: 30, Cols: 20}}, CellWidth: 8, CellHeight: 16}
	for _, c := range []struct {
		w, h             int
		room, cols, rows int
		sw, sh           int
	}{
		// Landscape: below, as high as it is.
		{800, 600, 0, 22, 8, 170, 128},
		// Portrait: at the right, as wide as it is.
		{600, 800, 1, 20, 14, 160, 213},
		// Small: at most 3 times.
		{20, 10, 0, 8, 2, 60, 30},
	} {
		l := Plan(c.w, c.h, r)
		if l.Room != c.room || l.Cols != c.cols || l.Rows != c.rows || l.ScreenW != c.sw || l.ScreenH != c.sh {
			t.Errorf("%dx%d: %+v", c.w, c.h, l)
		}
		if l.NeedW != 2*l.ScreenW {
			t.Errorf("%dx%d: guessed cells, need %d", c.w, c.h, l.NeedW)
		}
	}
	r.Exact = true
	if l := Plan(800, 600, r); l.NeedW != l.ScreenW {
		t.Errorf("exact: %+v", l)
	}
	if l := Plan(800, 600, Request{Rooms: []Room{{Rows: 0, Cols: 3}}}); l.Room != -1 {
		t.Errorf("no room: %+v", l)
	}
}

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestPrepare(t *testing.T) {
	dir := t.TempDir()
	r := Request{Rooms: []Room{{Rows: 10, Cols: 40}}, CellWidth: 8, CellHeight: 16, KittyID: 7}
	r.Backend = Vim
	res, err := Prepare(pngOf(800, 600), r, dir)
	if err != nil {
		t.Fatal(err)
	}
	if res.Width != 213 || res.Height != 160 || res.Cols != 27 || res.Rows != 10 || res.Room != 0 {
		t.Errorf("%+v", res)
	}
	if data, _ := os.ReadFile(res.File); len(data) != res.Width*res.Height*4 {
		t.Errorf("RGBA of %dx%d: %d bytes", res.Width, res.Height, len(data))
	}
	r.Backend = Kitty
	res, err = Prepare(pngOf(800, 600), r, dir)
	if err != nil {
		t.Fatal(err)
	}
	seq, _ := os.ReadFile(res.File)
	if !strings.HasPrefix(string(seq), "\x1b_Ga=T,f=100,t=d,i=7,c=27,r=10,C=1,q=2,m=") || !strings.HasSuffix(string(seq), "\x1b\\") {
		t.Errorf("%.80q", seq)
	}
	var enc strings.Builder
	for _, part := range strings.Split(string(seq), "\x1b\\")[:strings.Count(string(seq), "\x1b\\")] {
		enc.WriteString(part[strings.Index(part, ";")+1:])
	}
	data, err := base64.StdEncoding.DecodeString(enc.String())
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Dx() != 426 {
		t.Fatalf("%v %v", img.Bounds(), err)
	}
	if _, err := Prepare([]byte("not an image"), r, dir); err == nil {
		t.Error("no error")
	}
}
