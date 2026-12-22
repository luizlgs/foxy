# Como funciona

O caminho de uma mensagem que marca o bot, do Discord até a resposta.

```mermaid
flowchart TD
    U(["Usuário marca o bot<br/>@Foxy ou o cargo do bot"]) --> GW["Discord · Gateway<br/>evento MESSAGE_CREATE"]
    GW --> MEN["discordbot/mentions"]
    MEN --> FAST{"Formato exato?<br/>toca + link · pula · para · fila"}

    FAST -- "não" --> HIST["Discord · API REST<br/>histórico do canal + digitando…"]
    HIST --> AG["ollama/agent<br/>monta: skills + catálogo + histórico + mensagem"]
    SK[("skills/*.md<br/>lidas ao iniciar")] -.-> AG
    AG --> CLI["ollama/client<br/>POST /api/chat com JSON Schema"]
    CLI --> OL["Ollama · gemma4<br/>na sua máquina"]
    OL -- "erro ou demora" --> FB["Mensagem padrão"]
    OL --> ACAO{"JSON devolvido:<br/>campo acao"}

    ACAO -- "null" --> TXT["Texto da IA<br/>campo resposta"]
    ACAO -- "tocar_musica" --> LINK{"O link aparece<br/>nas mensagens?"}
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

Comandos no formato exato (`@Foxy toca <link>`, `pula`, `para`, `fila`) vão direto para a música, sem passar pela IA. Assim são mais rápidos e funcionam mesmo com o Ollama fora do ar. Todo o resto vai para a IA, que recebe o catálogo de ações e devolve um JSON com a ação pedida (ou `null`) e o texto da resposta.

[← Voltar para o README](../README.md)
