package history

import (
	"sync"

	"github.com/disgoorg/snowflake/v2"
)

const blockSize = 20

type Window struct {
	size, step int

	mu    sync.Mutex
	start map[snowflake.ID]snowflake.ID
}

func New(size int) *Window {
	return &Window{size: size, step: max(1, min(blockSize, size)), start: map[snowflake.ID]snowflake.ID{}}
}

func (w *Window) Size() int { return w.size }

func (w *Window) Limit() int { return w.size + w.step }

func (w *Window) Covers(channel, oldest snowflake.ID) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	start, ok := w.start[channel]
	return !ok || oldest <= start
}

func (w *Window) Cut(channel snowflake.ID, ids []snowflake.ID) int {
	if len(ids) == 0 {
		return 0
	}
	w.mu.Lock()
	defer w.mu.Unlock()

	latest := max(0, len(ids)-w.size)
	from := latest
	if start, ok := w.start[channel]; ok {
		from = 0
		for from < len(ids) && ids[from] < start {
			from++
		}
		kept := len(ids) - from
		if kept >= w.Limit() || (from > latest && kept <= w.size-w.step) {
			from = latest
		}
	}
	w.start[channel] = ids[from]
	return from
}
