package mstdn

import (
	"context"
	"fmt"
	"os"

	"github.com/Shougo/goda.vim/sdk"

	"github.com/gw31415/mstdn.vim/internal/api"
	"github.com/gw31415/mstdn.vim/internal/imageview"
	"github.com/gw31415/mstdn.vim/internal/timeline"
)

// detail(bufnr, id) is the status in full, for its popup: {lines, media
// (the number of attachments), url}.
func (p *Plugin) detail(ctx context.Context, params []any) (any, error) {
	_, s, err := p.statusAt(params)
	if err != nil {
		return nil, err
	}
	lines := timeline.Detail(s)
	ls := make([]any, len(lines))
	for i, l := range lines {
		ls[i] = l
	}
	t := s.Target()
	return map[string]any{"lines": ls, "media": int64(len(t.Media)), "url": t.URL}, nil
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
		res, err := p.prepare(m, req)
		if err != nil {
			p.notify("mstdn#preview#_error", token, err.Error())
			return nil
		}
		p.notify("mstdn#preview#_image", token, map[string]any{
			"file": res.File, "width": int64(res.Width), "height": int64(res.Height),
			"cols": int64(res.Cols), "rows": int64(res.Rows), "room": int64(res.Room),
		})
		return nil
	})
	return nil, nil
}

// prepare lays out the media m, downloads what that takes (the preview,
// if it has the pixels the screen shows) and prepares it.
func (p *Plugin) prepare(m api.Media, req imageview.Request) (imageview.Result, error) {
	var url string
	if w, h := m.Size(); w > 0 && h > 0 {
		l := imageview.Plan(w, h, req)
		url = m.ImageURL(l.NeedW, l.NeedH)
	} else {
		// The size unknown: the image itself.
		url = m.ImageURL(1<<30, 1<<30)
	}
	if url == "" {
		return imageview.Result{}, fmt.Errorf("the media has no image")
	}
	data, ok := p.images.Get(url)
	if !ok {
		var err error
		if data, err = p.client.Download(p.ctx, url); err != nil {
			return imageview.Result{}, err
		}
		p.images.Put(url, data)
	}
	p.mu.Lock()
	if p.tmp == "" {
		dir, err := os.MkdirTemp("", "mstdn-vim-")
		if err != nil {
			p.mu.Unlock()
			return imageview.Result{}, err
		}
		p.tmp = dir
	}
	dir := p.tmp
	p.mu.Unlock()
	return imageview.Prepare(data, req, dir)
}
