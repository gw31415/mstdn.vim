package mstdn

import (
	"sync"
	"time"

	"github.com/gw31415/mstdn.vim/internal/api"
)

// meter tells the editor how much of what is being fetched came: it calls
// fn(args..., done, total) as it comes (not more often than every
// meterEvery), and fn(args..., -1, -1) once it is over. total is -1 when
// it is not known. What is fetched may be in parts (the media of a status
// at once): they are added up.
type meter struct {
	p    *Plugin
	fn   string
	args []any

	mu    sync.Mutex
	parts map[int][2]int64
	last  time.Time
	over  bool
}

const meterEvery = 80 * time.Millisecond

func (p *Plugin) meter(fn string, args ...any) *meter {
	return &meter{p: p, fn: fn, args: args, parts: map[int][2]int64{}}
}

// part is the api.Progress of the part i.
func (m *meter) part(i int) api.Progress {
	return func(done, total int64) {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.over {
			return
		}
		m.parts[i] = [2]int64{done, total}
		finished := total >= 0 && done >= total
		if !finished && time.Since(m.last) < meterEvery {
			return
		}
		m.last = time.Now()
		var d, t int64
		for _, pt := range m.parts {
			d += pt[0]
			if pt[1] < 0 || t < 0 {
				t = -1
			} else {
				t += pt[1]
			}
		}
		m.p.notify(m.fn, append(append([]any{}, m.args...), d, t)...)
	}
}

// done says it is over.
func (m *meter) done() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.over {
		return
	}
	m.over = true
	m.p.notify(m.fn, append(append([]any{}, m.args...), int64(-1), int64(-1))...)
}
