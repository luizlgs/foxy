# foxy

Bot do Discord em Go usando [discordgo](https://github.com/bwmarrin/discordgo),
com respostas geradas por IA local via [Ollama](https://ollama.com).

## Estrutura

```
cmd/foxy/            ponto de entrada (main)
internal/config/     leitura de configuração (env / token.txt)
internal/bot/        sessão do Discord, registro e despacho de comandos
internal/commands/   um arquivo por slash command
internal/llm/        cliente HTTP da API do Ollama
internal/assistant/  monta a conversa (persona + histórico) e limita concorrência
```

## IA

O bot responde com a IA só quando alguém o marca numa mensagem
(`@Foxy me recomenda um filme`). Fora isso, fica quieto.

Requer o Ollama rodando com o modelo baixado:

```bash
ollama pull gemma4:12b
ollama serve   # ou abra o app Ollama
```

Configuração em `.env.example` (`OLLAMA_MODEL`, `BOT_PERSONA`, `BOT_HISTORY`...).
Se o Ollama estiver fora do ar, o bot responde uma mensagem padrão.

Teste contra o Ollama real:

```bash
OLLAMA_INTEGRATION=1 go test ./internal/assistant -run Integration -v
```

## Rodando

O token vem de `DISCORD_TOKEN` ou, se vazio, do arquivo `token.txt`.

```bash
export DISCORD_GUILD_ID=id_do_servidor   # opcional: comandos aparecem na hora
make run
```

O bot precisa ter sido convidado com os scopes `bot` e `applications.commands`,
e nos canais precisa de **View Channel**, **Send Messages** e **Read Message History**.

## Novo comando

1. Crie `internal/commands/meucomando.go` com uma função `MeuComando() Command`
   que preencha `Definition` (nome, descrição, opções) e `Handler`
   (responda com as funções de `respond.go`).
2. Adicione `MeuComando()` em `All()` em `internal/commands/commands.go`.
3. Reinicie o bot: os comandos são sincronizados com o Discord ao iniciar
   (novos são criados, alterados atualizados e removidos apagados).
