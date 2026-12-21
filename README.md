# foxy

Bot do Discord em Go usando [discordgo](https://github.com/bwmarrin/discordgo).

## Estrutura

```
cmd/foxy/            ponto de entrada (main)
internal/config/     leitura de configuração (env / token.txt)
internal/bot/        sessão do Discord, registro e despacho de comandos
internal/commands/   um arquivo por slash command
```

## Rodando

O token vem de `DISCORD_TOKEN` ou, se vazio, do arquivo `token.txt`.

```bash
export DISCORD_GUILD_ID=id_do_servidor   # opcional: comandos aparecem na hora
make run
```

O bot precisa ter sido convidado com os scopes `bot` e `applications.commands`.

## Novo comando

1. Crie `internal/commands/meucomando.go` com uma função `MeuComando() Command`
   (use `ping.go` como modelo).
2. Adicione `MeuComando()` em `All()` em `internal/commands/commands.go`.
3. Reinicie o bot: os comandos são sincronizados com o Discord ao iniciar
   (novos são criados, alterados atualizados e removidos apagados).
