// Package imageview prepares the images of statuses for the editor: scaled
// to the room there is, in the format of the way the editor shows them.
package imageview

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"sync"

	_ "image/gif"
	_ "image/jpeg"

	"golang.org/x/image/draw"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/webp"
)

// Backends: how the editor shows an image.
const (
	// Vim: a popup window with an image (Vim with +image): raw RGBA.
	Vim = "vim"
	// Nvim: vim.ui.img of Neovim: PNG.
	Nvim = "nvim"
	// Kitty: the editor writes the escape sequences of the kitty graphics
	// protocol to the terminal itself.
	Kitty = "kitty"
)

// Request is what the editor asks for.
type Request struct {
	Backend string `json:"backend"`
	// Rooms are the places the image may take, in cells (inside the
	// border); the image takes the one where it is the largest.
	Rooms []Room `json:"rooms"`
	// The size of a cell in pixels. Exact: measured (the pixels of the
	// screen), else a guess.
	CellWidth  int  `json:"cellWidth"`
	CellHeight int  `json:"cellHeight"`
	Exact      bool `json:"exact"`
	// KittyID is the image id of the kitty graphics protocol.
	KittyID int `json:"kittyId"`
}

// Room is a free area of the screen.
type Room struct {
	Rows int `json:"rows"`
	Cols int `json:"cols"`
}

// Result is the image prepared, in File.
type Result struct {
	File   string `json:"file"`
	Width  int    `json:"width"` // pixels
	Height int    `json:"height"`
	Cols   int    `json:"cols"` // cells
	Rows   int    `json:"rows"`
	Room   int    `json:"room"` // index of Request.Rooms
}

// MaxScale is how much an image is enlarged at most, to fill its room: a
// small image is not blown up into blocks.
const MaxScale = 3

// Layout is where and how large an image is shown.
type Layout struct {
	Room       int // index of Request.Rooms; -1: none fits
	Cols, Rows int // cells taken
	// The pixels on the screen, and the pixels to send: twice those of
	// the screen for a cell size guessed (a Retina display has more).
	ScreenW, ScreenH int
	NeedW, NeedH     int
}

// Plan lays out an image of w x h pixels: in the room where it is the
// largest, as large as the room lets it (at most MaxScale times), its
// shape kept.
func Plan(w, h int, r Request) Layout {
	best := Layout{Room: -1}
	cw, ch := max(r.CellWidth, 1), max(r.CellHeight, 1)
	if w <= 0 || h <= 0 {
		return best
	}
	for i, room := range r.Rooms {
		if room.Cols < 1 || room.Rows < 1 {
			continue
		}
		boxW, boxH := room.Cols*cw, room.Rows*ch
		// The scale that fills the box, as a fraction num/den.
		num, den := boxW, w
		if boxH*w < boxW*h {
			num, den = boxH, h
		}
		if num > MaxScale*den {
			num, den = MaxScale, 1
		}
		sw, sh := max(1, w*num/den), max(1, h*num/den)
		if sw*sh <= best.ScreenW*best.ScreenH {
			continue
		}
		best = Layout{Room: i, ScreenW: sw, ScreenH: sh,
			Cols: min(room.Cols, (sw+cw-1)/cw), Rows: min(room.Rows, (sh+ch-1)/ch)}
	}
	if best.Room < 0 {
		return best
	}
	k := 2
	if r.Exact || r.Backend == Vim {
		k = 1 // (Vim shows the pixels as they are.)
	}
	best.NeedW, best.NeedH = best.ScreenW*k, best.ScreenH*k
	return best
}

// MaxPixels is the most pixels of an image decoded.
const MaxPixels = 50_000_000

// decode decodes an image, if not too large.
func decode(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("cannot decode the image: %w", err)
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > MaxPixels {
		return nil, fmt.Errorf("the image is too large: %dx%d", cfg.Width, cfg.Height)
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("cannot decode the image: %w", err)
	}
	return img, nil
}

// Prepare decodes data, scales it and writes it for r.Backend to a file of
// dir.
func Prepare(data []byte, r Request, dir string) (Result, error) {
	return PrepareAs(data, r, 0, 0, dir)
}

// PrepareAs is Prepare, laid out as an image of w x h pixels (0: of the
// data): a preview, laid out as the original it stands for, takes the
// same cells as the original that replaces it.
func PrepareAs(data []byte, r Request, w, h int, dir string) (Result, error) {
	src, err := decode(data)
	if err != nil {
		return Result{}, err
	}
	b := src.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return Result{}, errors.New("empty image")
	}
	if w <= 0 || h <= 0 {
		w, h = b.Dx(), b.Dy()
	}
	l := Plan(w, h, r)
	if l.Room < 0 {
		return Result{}, errors.New("no room for the image")
	}
	cols, rows := l.Cols, l.Rows
	pw, ph := l.NeedW, l.NeedH
	if r.Backend != Vim && (pw > b.Dx() || ph > b.Dy()) {
		// The terminal enlarges it: no more pixels than the image has.
		pw, ph = b.Dx(), b.Dy()
	}
	dst := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)

	file, err := write(dst, r.Backend, r.KittyID, cols, rows, dir)
	if err != nil {
		return Result{}, err
	}
	return Result{File: file, Width: pw, Height: ph, Cols: cols, Rows: rows, Room: l.Room}, nil
}

// write writes img for backend to a file of dir, and returns its path.
func write(img *image.NRGBA, backend string, kittyID, cols, rows int, dir string) (string, error) {
	var out []byte
	switch backend {
	case Vim:
		out = img.Pix // (NRGBA, stride 4*width: no padding)
	case Nvim, Kitty:
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, img); err != nil {
			return "", err
		}
		out = buf.Bytes()
		if backend == Kitty {
			out = KittySequence(out, kittyID, cols, rows)
		}
	default:
		return "", fmt.Errorf("unknown backend %q", backend)
	}
	f, err := os.CreateTemp(dir, "image-*")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(out); err != nil {
		return "", err
	}
	return filepath.ToSlash(f.Name()), nil
}

// KittySequence is the escape sequences that put the PNG at the cursor,
// stretched to cols x rows cells, without moving the cursor.
func KittySequence(pngData []byte, id, cols, rows int) []byte {
	enc := base64.StdEncoding.EncodeToString(pngData)
	const chunk = 4096
	var b bytes.Buffer
	for i := 0; i < len(enc); i += chunk {
		end := min(i+chunk, len(enc))
		more := 0
		if end < len(enc) {
			more = 1
		}
		b.WriteString("\x1b_G")
		if i == 0 {
			fmt.Fprintf(&b, "a=T,f=100,t=d,i=%d,c=%d,r=%d,C=1,q=2,", id, cols, rows)
		}
		fmt.Fprintf(&b, "m=%d;%s\x1b\\", more, enc[i:end])
	}
	return b.Bytes()
}

// Cache keeps the last images downloaded.
type Cache struct {
	mu    sync.Mutex
	order []string
	data  map[string][]byte
	Size  int
}

// Get returns the data of url, if kept.
func (c *Cache) Get(url string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	d, ok := c.data[url]
	return d, ok
}

// Put keeps the data of url.
func (c *Cache) Put(url string, d []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.data == nil {
		c.data = map[string][]byte{}
	}
	if _, ok := c.data[url]; !ok {
		c.order = append(c.order, url)
	}
	c.data[url] = d
	for len(c.order) > max(c.Size, 1) {
		delete(c.data, c.order[0])
		c.order = c.order[1:]
	}
}
