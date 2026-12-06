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
	// The room: at most MaxCols x MaxRows cells of CellWidth x CellHeight
	// pixels.
	MaxCols    int `json:"maxCols"`
	MaxRows    int `json:"maxRows"`
	CellWidth  int `json:"cellWidth"`
	CellHeight int `json:"cellHeight"`
	// KittyID is the image id of the kitty graphics protocol.
	KittyID int `json:"kittyId"`
}

// Result is the image prepared, in File.
type Result struct {
	File   string `json:"file"`
	Width  int    `json:"width"` // pixels
	Height int    `json:"height"`
	Cols   int    `json:"cols"` // cells
	Rows   int    `json:"rows"`
}

// Fit returns the size of an image of w x h pixels scaled down to fit the
// room of r, and the cells it takes.
func Fit(w, h int, r Request) (pw, ph, cols, rows int) {
	cw, ch := max(r.CellWidth, 1), max(r.CellHeight, 1)
	boxW, boxH := max(r.MaxCols, 1)*cw, max(r.MaxRows, 1)*ch
	pw, ph = w, h
	if pw > boxW {
		pw, ph = boxW, max(1, h*boxW/w)
	}
	if ph > boxH {
		pw, ph = max(1, w*boxH/h), boxH
	}
	cols = min(max(1, (pw+cw-1)/cw), max(r.MaxCols, 1))
	rows = min(max(1, (ph+ch-1)/ch), max(r.MaxRows, 1))
	return pw, ph, cols, rows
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
	src, err := decode(data)
	if err != nil {
		return Result{}, err
	}
	b := src.Bounds()
	if b.Dx() == 0 || b.Dy() == 0 {
		return Result{}, errors.New("empty image")
	}
	pw, ph, cols, rows := Fit(b.Dx(), b.Dy(), r)
	if r.Backend != Vim {
		// The terminal scales it to the cells: twice the pixels guessed
		// (the cells may be larger, as on a Retina display), at most
		// those of the image.
		pw, ph, _, _ = Fit(b.Dx(), b.Dy(), Request{MaxCols: cols, MaxRows: rows,
			CellWidth: 2 * max(r.CellWidth, 1), CellHeight: 2 * max(r.CellHeight, 1)})
	}
	dst := image.NewNRGBA(image.Rect(0, 0, pw, ph))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Src, nil)

	var out []byte
	switch r.Backend {
	case Vim:
		out = dst.Pix // (NRGBA, stride 4*pw: no padding)
	case Nvim, Kitty:
		var buf bytes.Buffer
		if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&buf, dst); err != nil {
			return Result{}, err
		}
		out = buf.Bytes()
		if r.Backend == Kitty {
			out = KittySequence(out, r.KittyID, cols, rows)
		}
	default:
		return Result{}, fmt.Errorf("unknown backend %q", r.Backend)
	}
	f, err := os.CreateTemp(dir, "image-*")
	if err != nil {
		return Result{}, err
	}
	defer f.Close()
	if _, err := f.Write(out); err != nil {
		return Result{}, err
	}
	return Result{File: filepath.ToSlash(f.Name()), Width: pw, Height: ph, Cols: cols, Rows: rows}, nil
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
