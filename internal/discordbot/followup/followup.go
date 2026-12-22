// Package followup controla a "janela" de mensagens que o bot lê depois de
// responder a uma menção, mesmo sem ser marcado.
package followup

import (
	"sync"

	"github.com/disgoorg/snowflake/v2"
)

const (
	// PerMention é quantas mensagens seguintes (sem menção) o bot
	// acompanha depois de responder a uma menção.
	PerMention = 4
	// Max é o teto: menções seguidas somam, até esse limite.
	Max = 10
)

// Window conta, por canal, quantas das próximas mensagens o bot ainda vai
// ler sem ter sido marcado (para decidir se são para ele).
type Window struct {
	mu        sync.Mutex
	remaining map[snowflake.ID]int
}

// New cria uma janela vazia (nenhum canal aberto).
func New() *Window {
	return &Window{remaining: make(map[snowflake.ID]int)}
}

// Grant soma PerMention mensagens à janela do canal, até Max.
// Chame uma vez por mensagem respondida (várias menções na mesma mensagem
// contam como uma).
func (f *Window) Grant(channelID snowflake.ID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.remaining[channelID] = min(f.remaining[channelID]+PerMention, Max)
}

// Take consome uma mensagem da janela do canal. Devolve false se a janela
// está vazia (a mensagem não deve ser lida).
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

// Left devolve quantas mensagens ainda restam na janela do canal.
func (f *Window) Left(channelID snowflake.ID) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.remaining[channelID]
}
