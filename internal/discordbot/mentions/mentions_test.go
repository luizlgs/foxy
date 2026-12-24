package mentions

import (
	"foxy/internal/discordbot/catalog"
	"foxy/internal/discordbot/followup"
	"foxy/internal/ollama/agent"
	"testing"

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

func TestContainsName(t *testing.T) {
	names := []string{"Foxy", "foxy.bot"}
	cases := map[string]bool{
		"valeu foxy, vou ver hoje!": true,
		"FOXY!!":                    true,
		"é o Foxy.":                 true,
		"foxy":                      true,
		"o foxy.bot respondeu":      true,
		"(foxy)":                    true,
		"foxyzinho é legal":         false,
		"afoxy":                     false,
		"foxy_2":                    false,
		"fóxy":                      false,
		"maria, bora jogar?":        false,
		"":                          false,
		"foxyzinho e o foxy":        true,
	}
	for text, want := range cases {
		if got := containsName(text, names...); got != want {
			t.Errorf("%q: got %v, want %v", text, got, want)
		}
	}
	if containsName("foxy", "", "  ") {
		t.Error("nome vazio não deveria casar com nada")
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

func TestLeMensagemSemMencao(t *testing.T) {
	b := &Handler{followUps: followup.New()}
	const canal snowflake.ID = 10
	if b.reads(canal, false) {
		t.Error("fora da janela e sem o nome, deveria ignorar")
	}
	if !b.reads(canal, true) {
		t.Error("com o nome, deveria ler mesmo fora da janela")
	}
	b.followUps.Grant(canal)
	left := b.followUps.Left(canal)
	if !b.reads(canal, false) || !b.reads(canal, true) {
		t.Error("dentro da janela, deveria ler")
	}
	if got := b.followUps.Left(canal); got != left-2 {
		t.Errorf("restantes = %d, esperava %d", got, left-2)
	}
}
