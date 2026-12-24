<p align="center">
  <img src="assets/foxy-avatar.png" width="180" alt="Foxy, uma raposa em pixel art">
</p>

<h1 align="center">Foxy</h1>

<p align="center">
  O Foxy é um Bot de Discord em Go que conversa com IA local e toca músicas em canais de voz.
</p>

## Funcionalidades

**Conversa com IA**
- Responde quando é marcado, tanto pelo usuário (`@Foxy`) quanto pelo cargo que o Discord cria para o bot.
- Gera as respostas com um modelo rodando **na sua máquina** via [Ollama](https://ollama.com) (padrão: `gemma4:26b`). Nada sai para APIs externas.
- Usa as últimas mensagens do canal como contexto (`BOT_HISTORY`, padrão 100) e mostra "digitando…" enquanto pensa.
- Continua atento à conversa: depois de responder a uma menção, lê as **próximas 10 mensagens** do canal mesmo sem ser marcado, e responde ou executa ações (como tocar música) nas que forem para ele. Cada menção soma mais 10, até o teto de 15.
- Também lê qualquer mensagem que **cite o nome dele** ("foxy, toca essa"), mesmo fora dessa janela.
- Sem marcação, só responde se a mensagem for mesmo para ele: falar *sobre* o Foxy não conta. A IA decide pelo campo `worthResponse`, que é sempre `true` quando ele é marcado.
- Personalidade e regras definidas em arquivos `.md` na pasta `skills/`, sem mexer no código ([como funciona](docs/skills.md)).
- Se o Ollama estiver fora do ar ou demorar demais, responde com uma mensagem padrão em vez de ficar em silêncio.

**Ações a partir de pedidos livres**
- A cada menção, a IA recebe um **catálogo de ações** e diz se a mensagem pede alguma. "@Foxy coloca essa pra gente ouvir <link>" vira `tocar_musica`, e "@Foxy passa pra próxima" vira `pular_musica`.
- A resposta vem em JSON forçado por um JSON Schema (structured outputs do Ollama). A ação é sempre uma do catálogo ou `null`.

**Música em canais de voz**
- Toca links do YouTube e do YouTube Music no canal de voz de quem pediu, um ou vários por pedido (até 10).
- Mantém uma fila por servidor e aceita pular, parar e mostrar a fila.
- Sai do canal depois de 2 minutos com a fila vazia. Se alguém o desconectar, descarta a fila e entra de novo no próximo pedido.
- A voz usa criptografia de ponta a ponta (DAVE), obrigatória no Discord desde março de 2026.

**Segurança**
- As respostas nunca notificam `@everyone`, `@here` nem cargos. Só quem marcou o bot recebe notificação.
- A IA não consegue inventar links: o bot só baixa um link que aparece de verdade nas mensagens do canal.
- Só aceita links do YouTube e YouTube Music, com até 100 MB.

## Estrutura

```
cmd/foxy/                      ponto de entrada (main)
internal/config/               configuração (env, token.txt) e leitura das skills
internal/discordbot/           conexão com o Discord e registro de comandos
internal/discordbot/commands/  slash commands (hoje nenhum)
internal/discordbot/mentions/  responde quando marcam o bot (música ou IA) e às mensagens seguintes
internal/discordbot/catalog/   catálogo de ações que a IA pode pedir (e checagem dos links)
internal/discordbot/history/   janela do histórico do canal, que descarta as mensagens antigas em blocos
internal/discordbot/followup/  janela de mensagens lidas depois de uma menção (+10 por menção, até 15)
internal/discordbot/music/     yt-dlp + ffmpeg + fila por servidor
internal/ollama/client/        cliente HTTP da API do Ollama
internal/ollama/agent/         monta a conversa (skills + histórico + catálogo) e limita concorrência; prompt.md tem as instruções fixas
skills/                        skills em .md: personalidade e regras da IA
assets/                        imagens do README
docs/                          documentação: diagrama, bibliotecas e skills
```

## Rodando

Requisitos:

```bash
brew install go ollama yt-dlp ffmpeg
ollama pull gemma4:26b
ollama serve          # ou abra o app Ollama
```

No [Developer Portal](https://discord.com/developers/applications):
- Em **Bot → Privileged Gateway Intents**, ative a **Message Content Intent**. Sem ela, o Discord esconde o texto de quem marca o cargo do bot, e o bot nem conecta (erro `4014: Disallowed intent(s)`).
- Convide o bot com os scopes `bot` e `applications.commands`.
- Dê a ele as permissões **View Channel**, **Send Messages** e **Read Message History** nos canais de texto, e **Connect** e **Speak** nos de voz.

Depois:

```bash
make run
```

O token vem de `DISCORD_TOKEN` ou, se vazio, do arquivo `token.txt` (que está no `.gitignore`).

## Configuração

Todas as variáveis são opcionais, exceto o token. Veja `.env.example`.

| Variável | Padrão | O que faz |
|---|---|---|
| `DISCORD_TOKEN` | conteúdo de `token.txt` | Token do bot |
| `DISCORD_GUILD_ID` | (global) | Registra os slash commands só nesse servidor (aparecem na hora) |
| `OLLAMA_URL` | `http://localhost:11434` | Endereço do Ollama |
| `OLLAMA_MODEL` | `gemma4:26b` | Modelo usado |
| `OLLAMA_THINK` | `false` | Modo de raciocínio: respostas melhores, mas bem mais lentas |
| `BOT_HISTORY` | `100` | Mensagens anteriores do canal usadas como contexto (de `0` a `100`; `0` desliga). A janela cresce até 20% a mais e aí descarta as mais antigas de uma vez: com 100, vai até 119 e volta a 100. Assim o Ollama reaproveita o que já leu e responde mais rápido |
| `BOT_SKILLS_DIR` | `skills` | Pasta das skills |
| `MUSIC_DIR` | pasta temporária do sistema | Onde as músicas ficam enquanto tocam |
| `DEBUG` | (desligado) | Qualquer valor liga logs de debug |

## Música

```
@Foxy toca https://music.youtube.com/watch?v=...   baixa e toca (ou põe na fila)
@Foxy pula                                         pula a música atual
@Foxy para                                         limpa a fila e sai do canal
@Foxy fila                                         mostra o que está tocando e a fila
```

Também funciona com pedidos livres ("@Foxy bota esse som aí <link>"). O link pode estar em qualquer lugar da mensagem, e vários links entram na fila na ordem. Sem link, ele procura no histórico do canal: "@Foxy toca" usa o link mais recente que alguém mandou, e "@Foxy toca Evidências de novo" deixa a IA achar o link certo. Também dá para pedir várias de uma vez: "@Foxy põe as 3 últimas que pediram na fila". "pula", "para" e "fila" só são comandos quando vêm sozinhos: "@Foxy para de falar" vai para a IA.

Para adicionar uma ação ao catálogo, inclua uma entrada em `internal/discordbot/catalog/catalog.go`. A IA decide pela **descrição**, então explique quando usar a ação e dê exemplos de frases.

Se os downloads começarem a falhar, atualize o yt-dlp (`brew upgrade yt-dlp`). Tocar áudio do YouTube fora do player oficial vai contra os termos de uso do YouTube.

## Testes

```bash
make test                                                                  # testes unitários
OLLAMA_INTEGRATION=1 go test ./internal/ollama/agent -run Integration -v    # IA real
OLLAMA_INTEGRATION=1 go test ./internal/discordbot/mentions -run Integration -v  # IA escolhe as ações certas
MUSIC_INTEGRATION=1 go test ./internal/discordbot/music -run Integration -v      # YouTube real
```

## Novo slash command

1. Crie `internal/discordbot/commands/meucomando.go` com uma função `MeuComando() Command` que preencha `Create` (ex.: `discord.SlashCommandCreate{...}`) e `Handler` (responda com as funções de `respond.go`).
2. Adicione `MeuComando()` em `All()` em `internal/discordbot/commands/commands.go`.
3. Reinicie o bot. Os comandos são sincronizados com o Discord ao iniciar: novos são criados, alterados são atualizados e removidos são apagados.

## Documentação

- [Como funciona](docs/diagram.md): diagrama do fluxo completo, do Discord até a IA e a música.
- [Bibliotecas e ferramentas](docs/libs.md): o que o projeto usa e para quê.
- [Skills](docs/skills.md): como a personalidade e as regras da IA são definidas.
