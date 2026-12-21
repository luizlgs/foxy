# Foxy

Bot do Discord em Go usando [disgo](https://github.com/disgoorg/disgo),
com respostas geradas por IA local via [Ollama](https://ollama.com).

## Estrutura

```
cmd/foxy/                      ponto de entrada (main)
internal/config/               leitura de configuração (env / token.txt / skills)
internal/discordbot/           conexão com o Discord, menções e registro de comandos
internal/discordbot/commands/  um arquivo por slash command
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

## Rodando

O token vem de `DISCORD_TOKEN` ou, se vazio, do arquivo `token.txt`.

```bash
export DISCORD_GUILD_ID=id_do_servidor   # opcional: comandos aparecem na hora
make run
```

O bot precisa ter sido convidado com os scopes `bot` e `applications.commands`,
e nos canais precisa de **View Channel**, **Send Messages** e **Read Message History**.

## Novo comando

1. Crie `internal/discordbot/commands/meucomando.go` com uma função `MeuComando() Command`
   que preencha `Create` (ex.: `discord.SlashCommandCreate{...}`) e `Handler`
   (responda com as funções de `respond.go`).
2. Adicione `MeuComando()` em `All()` em `internal/discordbot/commands/commands.go`.
3. Reinicie o bot: os comandos são sincronizados com o Discord ao iniciar
   (novos são criados, alterados atualizados e removidos apagados).
