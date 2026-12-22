# Bibliotecas e ferramentas

| | Para quê |
|---|---|
| [disgo](https://github.com/disgoorg/disgo) `v0.21.0` | Cliente do Discord: Gateway, API REST, cache e voz |
| [snowflake](https://github.com/disgoorg/snowflake) `v2` | IDs do Discord |
| [dave-go](https://github.com/thomas-vilte/dave-go) `v0.6.1` | Criptografia de voz DAVE em Go puro, sobre a interface [godave](https://github.com/disgoorg/godave) e o [mls-go](https://github.com/thomas-vilte/mls-go) |
| [Ollama](https://ollama.com) + Gemma 4 | Modelo de IA local (API HTTP em `localhost:11434`) |
| [yt-dlp](https://github.com/yt-dlp/yt-dlp) | Baixa o áudio do YouTube / YouTube Music |
| [ffmpeg](https://ffmpeg.org) (com `libopus`) | Converte o áudio para Opus 48 kHz estéreo em quadros de 20 ms |

O resto é a biblioteca padrão do Go (`net/http`, `log/slog`, `os/exec`…). O cliente do Ollama e o leitor de Ogg/Opus foram escritos no projeto.

[← Voltar para o README](../README.md)
