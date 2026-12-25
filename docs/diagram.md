# Como funciona

O caminho de uma mensagem que marca o bot, do Discord até a resposta.

```mermaid
flowchart TD
    U(["Mensagem num canal"]) --> GW["Discord · Gateway<br/>evento MESSAGE_CREATE"]
    GW --> MEN{"discordbot/mentions<br/>marca o bot?<br/>@Foxy ou o cargo"}
    MEN -- "sim" --> FAST{"Formato exato?<br/>toca + link · pula · para · fila"}
    MEN -- "não" --> IGN["Ignora"]

    FAST -- "não" --> HIST["Discord · API REST<br/>histórico do canal + digitando…"]
    HIST --> AG["ollama/agent<br/>monta: skills + catálogo + links recentes + histórico + mensagem"]
    SK[("skills/*.md<br/>lidas ao iniciar")] -.-> AG
    AG --> CLI["ollama/client<br/>POST /api/chat com JSON Schema"]
    CLI --> OL["Ollama · gemma4<br/>na sua máquina"]
    OL -- "erro ou demora" --> FB["Mensagem padrão"]
    OL --> ACAO{"JSON devolvido:<br/>campo acao"}

    ACAO -- "null" --> TXT["Texto da IA<br/>campo resposta"]
    ACAO -- "tocar_musica" --> LINK{"Os links aparecem<br/>nas mensagens?"}
    LINK -- "não" --> PEDE["Pede o link"]
    ACAO -- "pular · parar · fila" --> MUS
    LINK -- "sim" --> MUS
    FAST -- "sim" --> MUS

    MUS["discordbot/music<br/>fila por servidor"] --> YT["yt-dlp baixa o áudio<br/>ffmpeg converte para Opus"]
    YT --> VOZ["Discord · canal de voz<br/>UDP + criptografia DAVE"]
    MUS --> ST["Status: Tocando agora, Pulei..."]

    TXT --> OUT
    FB --> OUT
    PEDE --> OUT
    ST --> OUT
    OUT["Discord · API REST<br/>responde à mensagem"]
```

Comandos no formato exato (`@Foxy toca <link>`, `pula`, `para`, `fila`) vão direto para a música, sem passar pela IA. Assim são mais rápidos e funcionam mesmo com o Ollama fora do ar. Todo o resto vai para a IA, que recebe o catálogo de ações e uma lista dos links recentes do canal, e devolve um JSON com o texto da resposta e a ação pedida (ou `null`).

Mensagens que não marcam o bot são ignoradas, mesmo que citem o nome dele. Elas só aparecem para a IA como histórico, quando alguém o marca depois.

[← Voltar para o README](../README.md)
