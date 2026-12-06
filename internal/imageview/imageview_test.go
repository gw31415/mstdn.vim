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

func TestFit(t *testing.T) {
	r := Request{MaxCols: 40, MaxRows: 10, CellWidth: 8, CellHeight: 16}
	for _, c := range []struct{ w, h, pw, ph, cols, rows int }{
		{800, 600, 213, 160, 27, 10},
		{100, 50, 100, 50, 13, 4},
		{1000, 100, 320, 32, 40, 2},
	} {
		pw, ph, cols, rows := Fit(c.w, c.h, r)
		if pw != c.pw || ph != c.ph || cols != c.cols || rows != c.rows {
			t.Errorf("%dx%d: %d %d %d %d", c.w, c.h, pw, ph, cols, rows)
		}
	}
}

func pngOf(w, h int) []byte {
	var b bytes.Buffer
	png.Encode(&b, image.NewNRGBA(image.Rect(0, 0, w, h)))
	return b.Bytes()
}

func TestPrepare(t *testing.T) {
	dir := t.TempDir()
	r := Request{MaxCols: 40, MaxRows: 10, CellWidth: 8, CellHeight: 16, KittyID: 7}
	r.Backend = Vim
	res, err := Prepare(pngOf(800, 600), r, dir)
	if err != nil {
		t.Fatal(err)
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
