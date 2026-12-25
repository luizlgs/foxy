package mentions

import (
	"slices"
	"sync"

	"github.com/disgoorg/snowflake/v2"

	"foxy/internal/ollama/agent"
)

const maxRecent = 5

type recentTurns struct {
	mu    sync.Mutex
	turns map[snowflake.ID][]agent.Turn
}

func (r *recentTurns) add(channel snowflake.ID, t agent.Turn) (before []agent.Turn) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.turns == nil {
		r.turns = map[snowflake.ID][]agent.Turn{}
	}
	before = r.turns[channel]
	if t.Content == "" {
		return before
	}
	after := append(slices.Clone(before), t)
	r.turns[channel] = after[max(0, len(after)-maxRecent):]
	return before
}
