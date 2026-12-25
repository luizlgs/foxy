package history

import (
	"testing"

	"github.com/disgoorg/snowflake/v2"
)

const channel snowflake.ID = 7

func lastIDs(newest, limit int) []snowflake.ID {
	var ids []snowflake.ID
	for id := max(1, newest-limit+1); id <= newest; id++ {
		ids = append(ids, snowflake.ID(id))
	}
	return ids
}

func TestRemoveDeVinteEmVinte(t *testing.T) {
	w := New(50)
	for newest := 500; newest < 600; newest++ {
		ids := lastIDs(newest, w.Limit())
		from := w.Cut(channel, ids)
		grown := (newest - 500) % 20
		if got := len(ids) - from; got != 50+grown {
			t.Fatalf("mensagem %d: janela com %d, esperava %d", newest, got, 50+grown)
		}
		if want := snowflake.ID(newest - grown - 49); ids[from] != want {
			t.Fatalf("mensagem %d: começa em %d, esperava %d", newest, ids[from], want)
		}
	}
}

func TestCanalNovoCresceAteOLimite(t *testing.T) {
	w := New(50)
	for newest := 1; newest < 70; newest++ {
		ids := lastIDs(newest, w.Limit())
		if from := w.Cut(channel, ids); from != 0 {
			t.Fatalf("com %d mensagens não deveria cortar, cortou %d", newest, from)
		}
	}
	if ids := lastIDs(70, w.Limit()); len(ids)-w.Cut(channel, ids) != 50 {
		t.Error("com 70 deveria voltar a 50")
	}
}

func TestMuitasMensagensDeUmaVez(t *testing.T) {
	w := New(50)
	w.Cut(channel, lastIDs(200, w.Limit()))
	if ids := lastIDs(900, w.Limit()); len(ids)-w.Cut(channel, ids) != 50 {
		t.Error("depois de um salto deveria recomeçar com 50")
	}
}

func TestMensagemApagadaECanaisSeparados(t *testing.T) {
	w := New(50)
	w.Cut(channel, lastIDs(200, w.Limit()))
	ids := lastIDs(205, w.Limit())
	var semInicio []snowflake.ID
	for _, id := range ids {
		if id != 151 {
			semInicio = append(semInicio, id)
		}
	}
	if from := w.Cut(channel, semInicio); semInicio[from] != 152 {
		t.Errorf("começo apagado: começa em %d, esperava 152", semInicio[from])
	}
	if ids := lastIDs(150, w.Limit()); len(ids)-w.Cut(8, ids) != 50 {
		t.Error("cada canal tem a sua janela")
	}
	if from := w.Cut(9, nil); from != 0 {
		t.Error("canal vazio")
	}
}

func TestTamanhoPequeno(t *testing.T) {
	w := New(1)
	if w.Limit() != 2 {
		t.Errorf("limite = %d", w.Limit())
	}
	for newest := 5; newest < 9; newest++ {
		if ids := lastIDs(newest, w.Limit()); len(ids)-w.Cut(channel, ids) != 1 {
			t.Errorf("janela de 1 deveria ficar em 1")
		}
	}
}
