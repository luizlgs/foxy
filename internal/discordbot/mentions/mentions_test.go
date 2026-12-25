package mentions

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"foxy/internal/discordbot/catalog"
	"foxy/internal/ollama/agent"
	"foxy/internal/ollama/client"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"
)

const (
	botID   snowflake.ID = 1001
	mariaID snowflake.ID = 2002
)

func ptr[T any](v T) *T { return &v }

var (
	botUser   = discord.User{ID: botID, Username: "foxy", GlobalName: ptr("Foxy"), Bot: true}
	mariaUser = discord.User{ID: mariaID, Username: "maria123", GlobalName: ptr("Maria")}
)

func TestMentionsUser(t *testing.T) {
	cases := []struct {
		name string
		msg  discord.Message
		want bool
	}{
		{"marca o bot", discord.Message{Mentions: []discord.User{mariaUser, botUser}}, true},
		{"marca outra pessoa", discord.Message{Mentions: []discord.User{mariaUser}}, false},
		{"sem menções", discord.Message{}, false},
		{"cita o nome sem marcar", discord.Message{Content: "foxy, toca essa"}, false},
		{"só @everyone", discord.Message{MentionEveryone: true}, false},
	}
	for _, c := range cases {
		if got := mentionsUser(c.msg, botID); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestReplaceMentions(t *testing.T) {
	got := replaceMentions("<@1001> fala com <@!2002> e <@2002>", []discord.User{botUser, mariaUser})
	want := "@Foxy fala com @Maria e @Maria"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if got := replaceMentions("sem menção", nil); got != "sem menção" {
		t.Errorf("sem menções: got %q", got)
	}
}

func TestAuthorName(t *testing.T) {
	semGlobal := discord.User{ID: 3, Username: "joao"}
	cases := []struct {
		name string
		msg  discord.Message
		want string
	}{
		{"apelido no servidor", discord.Message{Author: mariaUser, Member: &discord.Member{Nick: ptr("Mari")}}, "Mari"},
		{"apelido vazio usa nome de exibição", discord.Message{Author: mariaUser, Member: &discord.Member{Nick: ptr("")}}, "Maria"},
		{"member sem apelido", discord.Message{Author: mariaUser, Member: &discord.Member{}}, "Maria"},
		{"sem nome de exibição", discord.Message{Author: semGlobal}, "joao"},
	}
	for _, c := range cases {
		if got := authorName(c.msg); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestToTurn(t *testing.T) {
	user := toTurn(discord.Message{
		Author:   mariaUser,
		Content:  "<@1001> me recomenda um filme",
		Mentions: []discord.User{botUser},
	}, botID)
	if user.FromBot || user.Author != "Maria" || user.Content != "@Foxy me recomenda um filme" {
		t.Errorf("mensagem de usuário: %+v", user)
	}

	bot := toTurn(discord.Message{Author: botUser, Content: "Assiste Hereditário!"}, botID)
	if !bot.FromBot || bot.Content != "Assiste Hereditário!" {
		t.Errorf("mensagem do bot: %+v", bot)
	}
}

func TestBotRoleMentions(t *testing.T) {
	roles := map[snowflake.ID]discord.Role{
		50: {ID: 50, Name: "Foxy", Tags: &discord.RoleTag{BotID: ptr(botID)}},
		51: {ID: 51, Name: "OutroBot", Tags: &discord.RoleTag{BotID: ptr(snowflake.ID(9999))}},
		52: {ID: 52, Name: "Moderação"},
	}
	lookup := func(id snowflake.ID) (discord.Role, bool) {
		r, ok := roles[id]
		return r, ok
	}

	cases := []struct {
		name  string
		roles []snowflake.ID
		want  int
	}{
		{"cargo do Foxy", []snowflake.ID{50}, 1},
		{"cargo de outro bot", []snowflake.ID{51}, 0},
		{"cargo comum", []snowflake.ID{52}, 0},
		{"cargo fora do cache", []snowflake.ID{53}, 0},
		{"vários, um é do Foxy", []snowflake.ID{52, 50, 51}, 1},
		{"nenhum", nil, 0},
	}
	for _, c := range cases {
		got := botRoleMentions(discord.Message{MentionRoles: c.roles}, botID, lookup)
		if len(got) != c.want {
			t.Errorf("%s: got %d cargos, want %d", c.name, len(got), c.want)
		}
	}
}

func TestReplaceRoleMentions(t *testing.T) {
	roles := []discord.Role{{ID: 50, Name: "Foxy"}}
	got := replaceRoleMentions("<@&50> me recomenda um filme <@&52>", roles)
	if want := "@Foxy me recomenda um filme <@&52>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestLinkDoHistoricoIgnoraOBot(t *testing.T) {
	history := []agent.Turn{
		{Author: "maria", Content: "@Foxy toca https://youtu.be/abc"},
		{FromBot: true, Content: "Manda o link junto: `@Foxy toca https://music.youtube.com/watch?v=...`"},
	}
	if got := catalog.LastLink(userTexts(history)...); got != "https://youtu.be/abc" {
		t.Errorf("got %q, esperava o link da maria", got)
	}
}

type fakeLLM struct {
	reply string
	err   error
	calls int
	text  string
}

func (f *fakeLLM) Chat(_ context.Context, msgs []client.Message, _ any) (string, error) {
	f.calls++
	f.text = msgs[len(msgs)-1].Content
	return f.reply, f.err
}

func (f *fakeLLM) Preload(context.Context, []client.Message) error { return f.err }

func TestSemMarcacaoAIADecide(t *testing.T) {
	for _, c := range []struct {
		name, content string
		llm           fakeLLM
		want          bool
		wantCalls     int
	}{
		{"é para o bot", "foxy, tudo bem?", fakeLLM{reply: `{"responder":true}`}, true, 1},
		{"sem o nome também consulta", "e esse é bom?", fakeLLM{reply: `{"responder":true}`}, true, 1},
		{"não é para o bot", "bora jogar?", fakeLLM{reply: `{"responder":false}`}, false, 1},
		{"sem texto nem consulta", "  ", fakeLLM{reply: `{"responder":true}`}, false, 0},
		{"erro na IA fica em silêncio", "foxy, tudo bem?", fakeLLM{err: errors.New("fora do ar")}, false, 1},
	} {
		b := &Handler{ai: agent.New(&c.llm, ""), log: quietLog}
		got := b.isForBot(discord.Message{Author: mariaUser, Content: c.content}, nil, botID)
		if got != c.want || c.llm.calls != c.wantCalls {
			t.Errorf("%s: got %v com %d chamadas, esperava %v com %d", c.name, got, c.llm.calls, c.want, c.wantCalls)
		}
	}
}

func TestDecisaoTrocaMencoesPorNomes(t *testing.T) {
	f := &fakeLLM{reply: `{"responder":false}`}
	b := &Handler{ai: agent.New(f, ""), log: quietLog}
	b.isForBot(discord.Message{Author: mariaUser, Content: "<@2002> chama o foxy", Mentions: []discord.User{mariaUser}}, nil, botID)
	if !strings.HasSuffix(f.text, "Maria: @Maria chama o foxy") {
		t.Errorf("texto enviado = %q", f.text)
	}
}

func TestMensagensRecentes(t *testing.T) {
	var r recentTurns
	turn := func(s string) agent.Turn { return agent.Turn{Author: "maria", Content: s} }
	if before := r.add(10, turn("0")); len(before) != 0 {
		t.Errorf("primeira mensagem não tem anteriores: %+v", before)
	}
	for _, s := range []string{"1", "2", "3", "4", "5", "6"} {
		r.add(10, turn(s))
	}
	r.add(10, turn(""))
	before := r.add(10, turn("7"))
	if len(before) != maxRecent || before[0].Content != "2" || before[4].Content != "6" {
		t.Errorf("anteriores = %+v, esperava de 2 a 6", before)
	}
	if got := r.add(20, turn("outro")); len(got) != 0 {
		t.Errorf("cada canal tem as suas: %+v", got)
	}
}

func TestIntegrationDecideSeResponde(t *testing.T) {
	if os.Getenv("OLLAMA_INTEGRATION") == "" {
		t.Skip("defina OLLAMA_INTEGRATION=1 para rodar")
	}
	model := os.Getenv("OLLAMA_MODEL")
	if model == "" {
		model = "gemma4:26b"
	}
	ai := agent.New(client.New("http://localhost:11434", model, false), "")

	filme := []agent.Turn{
		{Author: "maria", Content: "@Foxy me recomenda um filme de terror"},
		{FromBot: true, Content: "Assiste Hereditário! É pesado mas vale muito a pena 👻"},
	}
	musica := []agent.Turn{
		{Author: "maria", Content: "@Foxy toca https://youtu.be/abc"},
		{FromBot: true, Content: "🎶 Tocando agora: **Evidências**"},
	}
	conversa := []agent.Turn{
		{Author: "joao", Content: "alguém vai jogar hoje?"},
		{Author: "ana", Content: "eu vou, umas nove"},
		{Author: "joao", Content: "fechou, chama o pedro"},
	}
	for _, c := range []struct {
		recent      []agent.Turn
		author, msg string
		want        bool
	}{
		{nil, "ana", "foxy, qual a capital da Austrália?", true},
		{nil, "ana", "bom dia foxy", true},
		{conversa, "ana", "o que você acha disso, foxy?", true},
		{conversa, "ana", "foxy toca https://youtu.be/xyz", true},
		{musica, "ana", "foxy, desliga o som", true},
		{nil, "ana", "foxy", true},
		{nil, "ana", "cala a boca foxy", true},
		{conversa, "ana", "o foxy tá muito lento hoje", false},
		{conversa, "ana", "joao, você viu o que o foxy falou ontem? kkkk", false},
		{nil, "ana", "acho que o foxy caiu, alguém reinicia ele", false},
		{musica, "ana", "ontem o foxy tocou umas músicas boas", false},
		{conversa, "ana", "maria, pede pro foxy tocar alguma coisa", false},
		{nil, "ana", "quem fez esse foxy aí?", false},

		{filme, "maria", "e esse filme tem muito jumpscare?", true},
		{filme, "maria", "já vi esse, me indica outro", true},
		{filme, "maria", "toca https://youtu.be/abc pra gente", true},
		{musica, "joao", "pula essa música aí", true},
		{conversa, "joao", "foxy tu é muito burro kkkk", true},
		{filme, "maria", "que indicação horrível, tu não entende nada de filme kkkk", true},
		{musica, "joao", "tu só toca música ruim hein bot", true},
		{conversa, "ana", "joao tu é muito ruim nesse jogo kkkk", false},
		{conversa, "ana", "esse foxy é burro demais né gente", false},
		{filme, "joao", "maria, bora jogar valorant mais tarde?", false},
		{filme, "ana", "alguém sabe que horas fecha o mercado?", false},
		{filme, "joao", "kkkkk", false},
		{musica, "joao", "maria, para com isso kkkk", false},
		{musica, "ana", "nossa, amo essa música", false},
		{conversa, "ana", "ele falou que não pode hoje", false},
		{conversa, "maria", "que horas mesmo?", false},
		{conversa, "maria", "vocês viram o jogo ontem?", false},
		{nil, "joao", "olha isso https://youtu.be/xyz", false},
		{nil, "joao", "tô com fome", false},
		{conversa, "joao", "você vem também?", false},
	} {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		start := time.Now()
		got, err := ai.ShouldAnswer(ctx, c.recent, agent.Turn{Author: c.author, Content: c.msg})
		cancel()
		t.Logf("(%s) %s: %q → %v", time.Since(start).Round(time.Millisecond), c.author, c.msg, got)
		if err != nil || got != c.want {
			t.Errorf("%q: got %v, %v; esperava %v", c.msg, got, err, c.want)
		}
	}
}
