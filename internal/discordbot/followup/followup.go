package followup

import (
	"sync"

	"github.com/disgoorg/snowflake/v2"
)

const (
	PerMention = 10
	Max        = 15
)

type Window struct {
	mu        sync.Mutex
	remaining map[snowflake.ID]int
}

func New() *Window {
	return &Window{remaining: make(map[snowflake.ID]int)}
}

func (f *Window) Grant(channelID snowflake.ID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.remaining[channelID] = min(f.remaining[channelID]+PerMention, Max)
}

func (f *Window) Take(channelID snowflake.ID) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := f.remaining[channelID]
	if n <= 0 {
		return false
	}
	if n == 1 {
		delete(f.remaining, channelID)
	} else {
		f.remaining[channelID] = n - 1
	}
	return true
}

func (f *Window) Left(channelID snowflake.ID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.remaining[channelID]
}
