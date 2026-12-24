package followup

import (
	"sync"
	"testing"

	"github.com/disgoorg/snowflake/v2"
)

const canal, outroCanal snowflake.ID = 10, 20

func takeAll(f *Window, ch snowflake.ID) int {
	n := 0
	for f.Take(ch) {
		n++
	}
	return n
}

func TestJanelaDeDezMensagens(t *testing.T) {
	f := New()
	if f.Take(canal) {
		t.Fatal("sem menção, nenhuma mensagem deveria ser lida")
	}
	f.Grant(canal)
	if n := takeAll(f, canal); n != 10 {
		t.Errorf("depois de uma menção, leu %d mensagens, esperava 10", n)
	}
}

func TestMencoesSomamAteQuinze(t *testing.T) {
	f := New()
	f.Grant(canal)
	f.Grant(canal)
	if got := f.Left(canal); got != 15 {
		t.Errorf("duas menções: %d, esperava o teto de 15", got)
	}
	f.Grant(canal)
	if n := takeAll(f, canal); n != 15 {
		t.Errorf("leu %d mensagens, esperava o teto de 15", n)
	}
}

func TestMencaoNoMeioDaJanelaSoma(t *testing.T) {
	f := New()
	f.Grant(canal)
	for range 7 {
		f.Take(canal)
	}
	f.Grant(canal)
	if got := f.Left(canal); got != 13 {
		t.Errorf("3 restantes + nova menção: %d, esperava 13", got)
	}
}

func TestJanelaPorCanal(t *testing.T) {
	f := New()
	f.Grant(canal)
	if f.Take(outroCanal) {
		t.Error("a menção num canal não deveria abrir janela em outro")
	}
	if got := f.Left(canal); got != 10 {
		t.Errorf("o outro canal não deveria consumir a janela: %d", got)
	}
}

func TestJanelaConcorrente(t *testing.T) {
	f := New()
	f.Grant(canal)
	f.Grant(canal)

	var wg sync.WaitGroup
	var mu sync.Mutex
	taken := 0
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if f.Take(canal) {
				mu.Lock()
				taken++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if taken != 15 {
		t.Errorf("50 mensagens ao mesmo tempo leram %d, esperava exatamente 15", taken)
	}
}
