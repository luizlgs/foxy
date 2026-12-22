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

func TestJanelaDeQuatroMensagens(t *testing.T) {
	f := New()
	if f.Take(canal) {
		t.Fatal("sem menção, nenhuma mensagem deveria ser lida")
	}
	f.Grant(canal)
	if n := takeAll(f, canal); n != 4 {
		t.Errorf("depois de uma menção, leu %d mensagens, esperava 4", n)
	}
}

func TestMencoesSomamAteODez(t *testing.T) {
	f := New()
	f.Grant(canal)
	f.Grant(canal) // 8
	if got := f.Left(canal); got != 8 {
		t.Errorf("duas menções: %d, esperava 8", got)
	}
	f.Grant(canal) // 12 → teto 10
	if got := f.Left(canal); got != 10 {
		t.Errorf("três menções: %d, esperava o teto de 10", got)
	}
	f.Grant(canal)
	if n := takeAll(f, canal); n != 10 {
		t.Errorf("leu %d mensagens, esperava o teto de 10", n)
	}
}

func TestMencaoNoMeioDaJanelaSoma(t *testing.T) {
	f := New()
	f.Grant(canal)
	f.Take(canal)
	f.Take(canal) // sobram 2
	f.Grant(canal)
	if got := f.Left(canal); got != 6 {
		t.Errorf("2 restantes + nova menção: %d, esperava 6", got)
	}
}

func TestJanelaPorCanal(t *testing.T) {
	f := New()
	f.Grant(canal)
	if f.Take(outroCanal) {
		t.Error("a menção num canal não deveria abrir janela em outro")
	}
	if got := f.Left(canal); got != 4 {
		t.Errorf("o outro canal não deveria consumir a janela: %d", got)
	}
}

func TestJanelaConcorrente(t *testing.T) {
	f := New()
	f.Grant(canal)
	f.Grant(canal) // 8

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
	if taken != 8 {
		t.Errorf("50 mensagens ao mesmo tempo leram %d, esperava exatamente 8", taken)
	}
}
