package mentions

import (
	"sync"

	"github.com/disgoorg/snowflake/v2"
)

const (
	// followUpPerMention é quantas mensagens seguintes (sem menção) o bot
	// acompanha depois de responder a uma menção.
	followUpPerMention = 4
	// followUpMax é o teto: menções seguidas somam, até esse limite.
	followUpMax = 10
)

// followUps conta, por canal, quantas das próximas mensagens o bot ainda vai
// ler sem ter sido marcado (para decidir se são para ele).
type followUps struct {
	mu        sync.Mutex
	remaining map[snowflake.ID]int
}

func newFollowUps() *followUps {
	return &followUps{remaining: make(map[snowflake.ID]int)}
}

// grant soma followUpPerMention mensagens à janela do canal, até followUpMax.
// Chame uma vez por mensagem respondida (várias menções na mesma mensagem
// contam como uma).
func (f *followUps) grant(channelID snowflake.ID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.remaining[channelID] = min(f.remaining[channelID]+followUpPerMention, followUpMax)
}

// take consome uma mensagem da janela do canal. Devolve false se a janela
// está vazia (a mensagem não deve ser lida).
func (f *followUps) take(channelID snowflake.ID) bool {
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

// left devolve quantas mensagens ainda restam na janela do canal.
func (f *followUps) left(channelID snowflake.ID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.remaining[channelID]
}
