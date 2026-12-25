package catalog

import (
	"foxy/internal/discordbot/music"
	"foxy/internal/ollama/agent"
)

type catalogEntry struct {
	action agent.Action
	music  music.Action
}

var musicCatalog = []catalogEntry{
	{
		action: agent.Action{
			Name:        "tocar_musica",
			Description: "Tocar uma ou mais músicas no canal de voz de quem pediu ou, se já houver uma tocando, pôr na fila (ex.: \"toca essa\", \"coloca pra gente ouvir\", \"toca essa depois\", \"adiciona na fila\", \"toca a última que fulano pediu\").",
			Params: []agent.Param{{
				Name:        "links",
				Description: "lista com o link do YouTube ou YouTube Music de cada música pedida, na ordem em que devem tocar: os da última mensagem ou, se ela não tiver link, os que alguém mandou antes na conversa para essas músicas; só as músicas pedidas, normalmente uma; null se nenhum link for da música pedida",
			}},
		},
		music: music.ActionPlay,
	},
	{
		action: agent.Action{
			Name:        "pular_musica",
			Description: "Pular a música que está tocando agora (ex.: \"passa essa\", \"próxima\").",
		},
		music: music.ActionSkip,
	},
	{
		action: agent.Action{
			Name:        "parar_musica",
			Description: "Parar a música, limpar a fila e sair do canal de voz (ex.: \"chega de música\", \"desliga o som\"). Não use para \"para de falar\".",
		},
		music: music.ActionStop,
	},
	{
		action: agent.Action{
			Name:        "mostrar_fila",
			Description: "Mostrar a música atual e as próximas da fila. Use sempre que perguntarem o que está tocando ou o que vem depois: as mensagens não dizem o que está tocando agora (ex.: \"o que tá tocando?\", \"qual a fila?\").",
		},
		music: music.ActionQueue,
	},
}

func Actions() []agent.Action {
	out := make([]agent.Action, len(musicCatalog))
	for i, e := range musicCatalog {
		out[i] = e.action
	}
	return out
}

func MusicAction(name string) (music.Action, bool) {
	for _, e := range musicCatalog {
		if e.action.Name == name {
			return e.music, true
		}
	}
	return music.ActionNone, false
}

func TrustedLink(fromAI string, texts ...string) string {
	want, err := music.NormalizeURL(fromAI)
	if err != nil {
		return ""
	}
	for _, text := range texts {
		for _, found := range music.FindURLs(text) {
			if got, err := music.NormalizeURL(found); err == nil && got == want {
				return got
			}
		}
	}
	return ""
}

func TrustedLinks(fromAI []string, texts ...string) []string {
	var out []string
	for _, link := range fromAI {
		if trusted := TrustedLink(link, texts...); trusted != "" {
			out = append(out, trusted)
		}
	}
	return out
}

const maxRecentLinks = 20

func RecentLinks(history []agent.Turn) []agent.Link {
	var out []agent.Link
	position := map[string]int{}
	credited := map[agent.Link]bool{}
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].FromBot {
			continue
		}
		found := music.FindURLs(history[i].Content)
		for j := len(found) - 1; j >= 0; j-- {
			url, err := music.NormalizeURL(found[j])
			link := agent.Link{URL: url, Author: history[i].Author}
			if err != nil || credited[link] {
				continue
			}
			if at, seen := position[url]; seen {
				out[at].Author += ", " + link.Author
			} else if len(out) < maxRecentLinks {
				position[url] = len(out)
				out = append(out, link)
			}
			credited[link] = true
		}
	}
	return out
}

func LastLink(texts ...string) string {
	for i := len(texts) - 1; i >= 0; i-- {
		for _, found := range music.FindURLs(texts[i]) {
			if link, err := music.NormalizeURL(found); err == nil {
				return link
			}
		}
	}
	return ""
}
