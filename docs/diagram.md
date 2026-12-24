# Como funciona

O caminho de uma mensagem que marca o bot, do Discord até a resposta.

```mermaid
flowchart TD
    U(["Mensagem num canal"]) --> GW["Discord · Gateway<br/>evento MESSAGE_CREATE"]
    GW --> MEN{"discordbot/mentions<br/>marca o bot?<br/>@Foxy ou o cargo"}
    MEN -- "sim" --> FAST{"Formato exato?<br/>toca + link · pula · para · fila"}
    MEN -- "não" --> JAN{"Cita o nome dele ou<br/>janela aberta no canal?<br/>até 10 mensagens após<br/>cada resposta, máx. 15"}
    JAN -- "não" --> IGN["Ignora"]
    JAN -- "sim" --> SEG["ollama/agent com catálogo<br/>a mensagem é para o bot?"]
    SEG -- "worthResponse false" --> IGN
    SEG -- "worthResponse true" --> ACAO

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
    OUT -. "se foi menção: abre +10 na janela" .-> JAN
```

Comandos no formato exato (`@Foxy toca <link>`, `pula`, `para`, `fila`) vão direto para a música, sem passar pela IA. Assim são mais rápidos e funcionam mesmo com o Ollama fora do ar. Todo o resto vai para a IA, que recebe o catálogo de ações e uma lista dos links recentes do canal, e devolve um JSON com o texto da resposta, o `worthResponse` e a ação pedida (ou `null`).

Depois de responder a uma menção, o bot abre uma "janela" no canal: lê as próximas 10 mensagens mesmo sem ser marcado (cada menção soma mais 10, até o teto de 15). Mensagens que citam o nome do bot são lidas mesmo com a janela fechada. Para cada uma, a IA decide pelo `worthResponse` se a mensagem é para ele; falar *sobre* ele não conta. Se for, ele responde ou executa a ação pedida, como faria se fosse marcado. O atalho do formato exato não vale aqui: sem marcação, toda mensagem passa pela IA.

[← Voltar para o README](../README.md)
