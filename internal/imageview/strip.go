package imageview

import (
	"errors"
	"image"
	"image/color"

	"golang.org/x/image/draw"
)

// StripRequest asks for the thumbnails of the media of a status side by
// side, in at most Cols x Rows cells.
type StripRequest struct {
	Backend    string `json:"backend"`
	Cols       int    `json:"cols"`
	Rows       int    `json:"rows"`
	CellWidth  int    `json:"cellWidth"`
	CellHeight int    `json:"cellHeight"`
	Exact      bool   `json:"exact"`
	KittyID    int    `json:"kittyId"`
	// Selected is the thumbnail framed (from 1; 0: none).
	Selected int `json:"selected"`
}

// Frame is the color of the frame of the thumbnail selected.
var Frame = color.NRGBA{0xe0, 0xaf, 0x68, 0xff}

// Strip puts the images side by side, as high as Rows cells (lower if
// they are too wide for Cols), with a cell between them; an image nil
// (not downloaded) is a gray box. The image is Cols' x Rows' cells
// exactly (transparent around them), so that the terminal does not
// stretch it.
func Strip(imgs []image.Image, r StripRequest, dir string) (Result, error) {
	if len(imgs) == 0 || r.Cols < 1 || r.Rows < 1 {
		return Result{}, errors.New("no thumbnails")
	}
	k := 2
	if r.Exact || r.Backend == Vim {
		k = 1
	}
	cw, ch := max(r.CellWidth, 1)*k, max(r.CellHeight, 1)*k
	h := r.Rows * ch
	gap := cw
	widths := make([]int, len(imgs))
	sum := 0
	for i, img := range imgs {
		w := h * 4 / 3
		if img != nil {
			if b := img.Bounds(); b.Dx() > 0 && b.Dy() > 0 {
				w = max(1, b.Dx()*h/b.Dy())
			}
		}
		widths[i] = w
		sum += w
	}
	if room := r.Cols*cw - gap*(len(imgs)-1); sum > room {
		if room < len(imgs) {
			return Result{}, errors.New("no room for the thumbnails")
		}
		// Lower, to be as wide as the room.
		h = max(1, h*room/sum)
		for i := range widths {
			widths[i] = max(1, widths[i]*room/sum)
		}
		sum = sumOf(widths)
	}
	total := sum + gap*(len(imgs)-1)
	cols, rows := (total+cw-1)/cw, (h+ch-1)/ch
	dst := image.NewNRGBA(image.Rect(0, 0, cols*cw, rows*ch))
	x := 0
	for i, img := range imgs {
		rect := image.Rect(x, 0, x+widths[i], h)
		if img != nil {
			draw.CatmullRom.Scale(dst, rect, img, img.Bounds(), draw.Src, nil)
		} else {
			draw.Draw(dst, rect, image.NewUniform(color.NRGBA{0x60, 0x60, 0x60, 0xff}), image.Point{}, draw.Src)
		}
		if i+1 == r.Selected {
			frame(dst, rect, max(2, k*2))
		}
		x += widths[i] + gap
	}
	file, err := write(dst, r.Backend, r.KittyID, cols, rows, dir)
	if err != nil {
		return Result{}, err
	}
	return Result{File: file, Width: dst.Bounds().Dx(), Height: dst.Bounds().Dy(), Cols: cols, Rows: rows}, nil
}

func sumOf(xs []int) int {
	s := 0
	for _, x := range xs {
		s += x
	}
	return s
}

// frame draws a frame of t pixels inside r.
func frame(img *image.NRGBA, r image.Rectangle, t int) {
	u := image.NewUniform(Frame)
	t = min(t, r.Dx()/2, r.Dy()/2)
	for _, e := range []image.Rectangle{
		image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+t),
		image.Rect(r.Min.X, r.Max.Y-t, r.Max.X, r.Max.Y),
		image.Rect(r.Min.X, r.Min.Y, r.Min.X+t, r.Max.Y),
		image.Rect(r.Max.X-t, r.Min.Y, r.Max.X, r.Max.Y),
	} {
		draw.Draw(img, e, u, image.Point{}, draw.Src)
	}
}

// Decode decodes an image (nil if it cannot).
func Decode(data []byte) image.Image {
	img, err := decode(data)
	if err != nil {
		return nil
	}
	return img
}
