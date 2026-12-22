# Foxy

Bot do Discord em Go usando [disgo](https://github.com/disgoorg/disgo),
com respostas geradas por IA local via [Ollama](https://ollama.com).

## Estrutura

```
cmd/foxy/                      ponto de entrada (main)
internal/config/               leitura de configuração (env / token.txt / skills)
internal/discordbot/           conexão com o Discord e registro de comandos
internal/discordbot/commands/  um arquivo por slash command
internal/discordbot/mentions/  responde quando marcam o bot (música ou IA)
internal/discordbot/music/     yt-dlp + ffmpeg + fila por servidor para tocar música
internal/ollama/client/        cliente HTTP da API do Ollama
internal/ollama/agent/         monta a conversa (skills + histórico) e limita concorrência
skills/                        skills em .md: personalidade e instruções da IA
```

## IA

O bot responde com a IA só quando alguém o marca numa mensagem
(`@Foxy me recomenda um filme`). Fora isso, fica quieto.

Requer o Ollama rodando com o modelo baixado:

```bash
ollama pull gemma4:12b
ollama serve   # ou abra o app Ollama
```

Configuração em `.env.example` (`OLLAMA_MODEL`, `BOT_HISTORY`, `BOT_SKILLS_DIR`...).
Se o Ollama estiver fora do ar, o bot responde uma mensagem padrão.

Teste contra o Ollama real:

```bash
OLLAMA_INTEGRATION=1 go test ./internal/ollama/agent -run Integration -v
```

## Skills

O comportamento da IA é definido por arquivos `.md` na pasta `skills/`.
A personalidade fica em `skills/personalidade.md`.

Ao iniciar, o bot lê todos os `skills/*.md` (ordem alfabética, sem subpastas)
e junta o conteúdo no prompt de sistema do modelo. Para criar uma skill, crie
um `.md` novo com instruções diretas ("quando X, faça Y"; "nunca faça Z") e
reinicie o bot. O log de inicialização mostra quais skills foram carregadas.

Todas as skills vão em todas as conversas: mantenha-as curtas.

## Música

Com alguém num canal de voz, marque o bot:

```
@Foxy toca https://music.youtube.com/watch?v=...   baixa e toca (ou põe na fila)
@Foxy pula                                         pula a música atual
@Foxy para                                         limpa a fila e sai do canal
@Foxy fila                                         mostra o que está tocando e a fila
```

Não precisa ser nesse formato: o bot entende pedidos como "@Foxy coloca essa
pra gente ouvir <link>" ou "@Foxy passa pra próxima". A cada menção, a IA
recebe um **catálogo de ações** (`internal/discordbot/mentions/catalog.go`) e
responde em JSON com a ação pedida (ou `null`) e o texto da resposta. O formato
exato acima é executado direto, sem esperar a IA. O link só é aceito se
aparecer nas mensagens: a IA não consegue inventar um link para o bot baixar.

Para testar se a IA escolhe as ações certas:

```bash
OLLAMA_INTEGRATION=1 go test ./internal/discordbot/mentions -run Integration -v
```

O bot entra no canal de quem pediu, baixa o áudio com o **yt-dlp** (só links
do YouTube/YouTube Music, até 100 MB), converte para Opus com o **ffmpeg** e
toca com criptografia de ponta a ponta (DAVE, via
[dave-go](https://github.com/thomas-vilte/dave-go)). Os arquivos ficam em
`MUSIC_DIR` só enquanto tocam. Com a fila vazia por 2 minutos, o bot sai do canal.

Requer:

```bash
brew install yt-dlp ffmpeg
```

e as permissões **Connect** e **Speak** nos canais de voz. Se downloads
começarem a falhar, atualize o yt-dlp (`brew upgrade yt-dlp`).

Teste contra o YouTube real:

```bash
MUSIC_INTEGRATION=1 go test ./internal/discordbot/music -run Integration -v
```

## Rodando

O token vem de `DISCORD_TOKEN` ou, se vazio, do arquivo `token.txt`.

```bash
export DISCORD_GUILD_ID=id_do_servidor   # opcional: comandos aparecem na hora
make run
```

No Developer Portal, em **Bot → Privileged Gateway Intents**, a **Message Content
Intent** precisa estar ativada: sem ela o Discord esconde o texto de quem marca o
cargo do bot, e o bot nem conecta (erro `4014: Disallowed intent(s)`).

O bot precisa ter sido convidado com os scopes `bot` e `applications.commands`,
e nos canais precisa de **View Channel**, **Send Messages** e **Read Message History**.

## Novo comando

1. Crie `internal/discordbot/commands/meucomando.go` com uma função `MeuComando() Command`
   que preencha `Create` (ex.: `discord.SlashCommandCreate{...}`) e `Handler`
   (responda com as funções de `respond.go`).
2. Adicione `MeuComando()` em `All()` em `internal/discordbot/commands/commands.go`.
3. Reinicie o bot: os comandos são sincronizados com o Discord ao iniciar
   (novos são criados, alterados atualizados e removidos apagados).
