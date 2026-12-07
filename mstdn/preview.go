package mstdn

import (
	"context"
	"fmt"
	"image"
	"os"
	"sync"

	"github.com/Shougo/goda.vim/sdk"

	"github.com/gw31415/mstdn.vim/internal/api"
	"github.com/gw31415/mstdn.vim/internal/imageview"
	"github.com/gw31415/mstdn.vim/internal/timeline"
)

// detail(bufnr, id [, text [, media]]) is the status in full, for its
// popup: {lines, media (the number of attachments), url, links (the URL
// of the status, then those in it), cw (it has a CW), sensitive (its media
// are marked so), images (the media are to be shown)}. With text, what
// the CW hides is shown; with media, the media marked sensitive.
func (p *Plugin) detail(ctx context.Context, params []any) (any, error) {
	_, s, err := p.statusAt(params)
	if err != nil {
		return nil, err
	}
	flag := func(i int) bool {
		if len(params) <= i {
			return false
		}
		switch v := params[i].(type) {
		case bool:
			return v
		default:
			n, _ := sdk.Int(v)
			return n != 0
		}
	}
	text, media := flag(2), flag(3)
	lines := timeline.Detail(s, text, media)
	ls := make([]any, len(lines))
	for i, l := range lines {
		ls[i] = l
	}
	t := s.Target()
	links := []any{}
	if t.URL != "" {
		links = append(links, t.URL)
	}
	if t.SpoilerText == "" || text {
		for _, l := range api.Links(t.Content) {
			links = append(links, l)
		}
	}
	sensitive := t.Sensitive && len(t.Media) > 0
	return map[string]any{
		"lines": ls, "media": int64(len(t.Media)), "url": t.URL, "links": links,
		"cw": t.SpoilerText != "", "sensitive": sensitive,
		"images": len(t.Media) > 0 && (!sensitive || media),
	}, nil
}

// image(bufnr, id, n, request, token) prepares the n-th (from 1) media
// of the status as imageview.Request asks, and gives it to
// mstdn#preview#_image(token, result), or the error to
// mstdn#preview#_error(token, message).
func (p *Plugin) image(ctx context.Context, params []any) (any, error) {
	_, s, err := p.statusAt(params)
	if err != nil {
		return nil, err
	}
	var n int
	var req imageview.Request
	var token any
	if err := sdk.DecodeArgs(params[2:], &n, &req, &token); err != nil {
		return nil, err
	}
	t := s.Target()
	if n < 1 || n > len(t.Media) {
		return nil, fmt.Errorf("no media %d", n)
	}
	m := t.Media[n-1]
	p.background(func() error {
		// (mstdn#preview#_progress(token, done, total) as it comes.)
		meter := p.meter("mstdn#preview#_progress", token)
		defer meter.done()
		show := func(url string) error {
			res, err := p.prepare(m, url, req, meter.part(0))
			if err != nil {
				return err
			}
			p.notify("mstdn#preview#_image", token, map[string]any{
				"file": res.File, "width": int64(res.Width), "height": int64(res.Height),
				"cols": int64(res.Cols), "rows": int64(res.Rows), "room": int64(res.Room),
			})
			return nil
		}
		url := p.imageURL(m, req)
		if !p.cached(url) {
			// The frame of the image, where it will be, while it comes.
			w, h := m.Size()
			if w <= 0 || h <= 0 {
				w, h = 4, 3 // (a guess: it is drawn again if it is not so)
			}
			if l := imageview.Plan(w, h, req); l.Room >= 0 {
				p.notify("mstdn#preview#_frame", token, map[string]any{
					"cols": int64(l.Cols), "rows": int64(l.Rows), "room": int64(l.Room),
				})
			}
		}
		if err := show(url); err != nil {
			p.notify("mstdn#preview#_error", token, err.Error())
		}
		return nil
	})
	return nil, nil
}

// thumbnails(bufnr, id, request, token) puts the previews of the media of
// the status side by side as imageview.StripRequest asks, and gives them to
// mstdn#preview#_thumbs(token, result), or the error to
// mstdn#preview#_error(token, message).
func (p *Plugin) thumbnails(ctx context.Context, params []any) (any, error) {
	_, s, err := p.statusAt(params)
	if err != nil {
		return nil, err
	}
	var req imageview.StripRequest
	var token any
	if err := sdk.DecodeArgs(params[2:], &req, &token); err != nil {
		return nil, err
	}
	media := s.Target().Media
	if len(media) == 0 {
		return nil, fmt.Errorf("no media")
	}
	p.background(func() error {
		meter := p.meter("mstdn#preview#_progress", token)
		defer meter.done()
		imgs := make([]image.Image, len(media))
		var wg sync.WaitGroup
		for i, m := range media {
			url := m.PreviewURL
			if url == "" && m.Type == "image" {
				url = m.URL
			}
			if url == "" {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				if data, err := p.download(url, meter.part(i)); err == nil {
					imgs[i] = imageview.Decode(data)
				}
			}()
		}
		wg.Wait()
		dir, err := p.tmpDir()
		if err == nil {
			var res imageview.Result
			if res, err = imageview.Strip(imgs, req, dir); err == nil {
				p.notify("mstdn#preview#_thumbs", token, map[string]any{
					"file": res.File, "width": int64(res.Width), "height": int64(res.Height),
					"cols": int64(res.Cols), "rows": int64(res.Rows),
				})
				return nil
			}
		}
		p.notify("mstdn#preview#_error", token, err.Error())
		return nil
	})
	return nil, nil
}

// cached says whether the data of url is kept, in memory or on disk.
func (p *Plugin) cached(url string) bool {
	_, ok := p.images.Get(url)
	return ok || p.cache.HasMedia(url)
}

// download returns the data of url: kept in memory, else on disk (the
// cache), else downloaded (and kept), telling progress how it comes.
func (p *Plugin) download(url string, progress api.Progress) ([]byte, error) {
	if data, ok := p.images.Get(url); ok {
		return data, nil
	}
	if data, ok := p.cache.Media(url); ok {
		p.images.Put(url, data)
		return data, nil
	}
	ctx := p.ctx
	if progress != nil {
		ctx = api.WithProgress(ctx, progress)
	}
	data, err := p.client.Download(ctx, url)
	if err != nil {
		return nil, err
	}
	p.images.Put(url, data)
	if err := p.cache.PutMedia(url, data); err != nil {
		fmt.Fprintf(os.Stderr, "mstdn: cache: %v\n", err)
	}
	return data, nil
}

// tmpDir is the directory of the images prepared, made the first time.
func (p *Plugin) tmpDir() (string, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tmp == "" {
		dir, err := os.MkdirTemp("", "mstdn-vim-")
		if err != nil {
			return "", err
		}
		p.tmp = dir
	}
	return p.tmp, nil
}

// imageURL is the URL of the image of the media m to show as req asks: the
// preview if it has the pixels the screen shows, else the original.
func (p *Plugin) imageURL(m api.Media, req imageview.Request) string {
	if w, h := m.Size(); w > 0 && h > 0 {
		l := imageview.Plan(w, h, req)
		return m.ImageURL(l.NeedW, l.NeedH)
	}
	// The size unknown: the image itself.
	return m.ImageURL(1<<30, 1<<30)
}

// prepare downloads url, an image of the media m, and prepares it as req
// asks, laid out as the original of m.
func (p *Plugin) prepare(m api.Media, url string, req imageview.Request, progress api.Progress) (imageview.Result, error) {
	if url == "" {
		return imageview.Result{}, fmt.Errorf("the media has no image")
	}
	data, err := p.download(url, progress)
	if err != nil {
		return imageview.Result{}, err
	}
	dir, err := p.tmpDir()
	if err != nil {
		return imageview.Result{}, err
	}
	w, h := m.Size()
	return imageview.PrepareAs(data, req, w, h, dir)
}
