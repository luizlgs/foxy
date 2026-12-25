# Como funciona

O caminho de uma mensagem, do Discord até a resposta.

```mermaid
flowchart TD
    U(["Mensagem num canal"]) --> GW["Discord · Gateway<br/>evento MESSAGE_CREATE"]
    GW --> MEN{"discordbot/mentions<br/>marca o bot?<br/>@Foxy ou o cargo"}
    MEN -- "sim" --> FAST{"Formato exato?<br/>toca + link · pula · para · fila"}
    MEN -- "não" --> NOME{"Tem a palavra<br/>foxy no texto?"}
    NOME -- "não" --> IGN["Ignora"]
    NOME -- "sim" --> DEC{"ollama/agent · decide.md<br/>só o texto da mensagem:<br/>é para responder?"}
    DEC -- "não ou erro" --> IGN
    DEC -- "sim" --> FAST

    FAST -- "não" --> HIST["Discord · API REST<br/>histórico do canal + digitando…"]
    HIST --> AG["ollama/agent<br/>monta: skills + instruções e catálogo + histórico + links recentes + mensagem"]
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

Sem marcação, o bot só considera mensagens com a palavra "foxy". Nesse caso, ele faz uma requisição curta com as instruções de `decide.md` e o texto da mensagem, sem histórico, e a IA devolve `responder` como `true` ou `false`. Se for `true`, a mensagem segue o mesmo caminho de uma menção; se for `false` ou der erro, ele fica em silêncio. As outras mensagens só aparecem para a IA como histórico.

A ordem do prompt é proposital: o que nunca muda fica no começo e o que sempre muda, no fim. O Ollama reaproveita o que já leu até o primeiro trecho diferente, então só precisa ler as mensagens novas, os links e a pergunta.

Ao ligar, o bot aquece esse cache em segundo plano (`warmup.go`). São duas requisições com a mesma parte fixa e continuações diferentes, porque o Ollama só guarda um ponto reutilizável onde duas requisições divergem.

[← Voltar para o README](../README.md)
