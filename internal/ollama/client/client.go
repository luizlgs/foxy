// Package client é um cliente mínimo para a API de chat do Ollama.
// Não sabe nada de Discord.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// Papéis das mensagens enviadas ao modelo.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
)

// Message é uma mensagem da conversa.
type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// Client conversa com um servidor Ollama.
type Client struct {
	baseURL string
	model   string
	think   bool
	http    *http.Client
}

// New cria um cliente. baseURL é algo como "http://localhost:11434".
// think liga o modo de raciocínio de modelos que o suportam: respostas
// melhores, mas bem mais lentas.
func New(baseURL, model string, think bool) *Client {
	return &Client{
		baseURL: strings.TrimRight(baseURL, "/"),
		model:   model,
		think:   think,
		// Sem timeout aqui: o limite vem do context de cada chamada.
		http: &http.Client{},
	}
}

// Model devolve o nome do modelo usado.
func (c *Client) Model() string { return c.model }

type chatRequest struct {
	Model     string    `json:"model"`
	Messages  []Message `json:"messages"`
	Stream    bool      `json:"stream"`
	Think     bool      `json:"think"`
	KeepAlive string    `json:"keep_alive"`
	// Format é um JSON Schema: força a resposta do modelo a seguir esse
	// formato (structured outputs). Omitido = texto livre.
	Format  any          `json:"format,omitempty"`
	Options *chatOptions `json:"options,omitempty"`
}

type chatOptions struct {
	NumPredict int `json:"num_predict"`
}

// maxTokens limita o tamanho de cada resposta do modelo. Uma mensagem do
// Discord (2000 caracteres) cabe com folga; o limite evita que o modelo
// gere texto sem fim e trave a chamada.
const maxTokens = 1024

type chatResponse struct {
	Message Message `json:"message"`
	Error   string  `json:"error"`
}

// Chat envia a conversa e devolve o texto da resposta do modelo. format é um
// JSON Schema que a resposta deve seguir (nil = texto livre); nesse caso o
// texto devolvido é o JSON.
func (c *Client) Chat(ctx context.Context, msgs []Message, format any) (string, error) {
	body, err := json.Marshal(chatRequest{
		Model:    c.model,
		Messages: msgs,
		Stream:   false,
		Think:    c.think,
		Format:   format,
		Options:  &chatOptions{NumPredict: maxTokens},
		// Mantém o modelo carregado entre conversas para não esperar o
		// carregamento a cada mensagem.
		KeepAlive: "30m",
	})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/chat", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("chamando ollama: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("lendo resposta do ollama: %w", err)
	}

	var out chatResponse
	if err := json.Unmarshal(data, &out); err != nil {
		return "", fmt.Errorf("ollama respondeu %s: %s", resp.Status, truncate(string(data), 200))
	}
	if resp.StatusCode != http.StatusOK || out.Error != "" {
		return "", fmt.Errorf("ollama respondeu %s: %s", resp.Status, out.Error)
	}
	return strings.TrimSpace(out.Message.Content), nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
