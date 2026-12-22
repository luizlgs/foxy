package agent

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Action é uma ação do catálogo que o modelo pode pedir para executar
// (ex.: tocar uma música). O agente não executa nada: só devolve qual ação
// o modelo escolheu e com quais parâmetros.
type Action struct {
	// Name é o identificador que o modelo devolve (ex.: "tocar_musica").
	Name string
	// Description diz ao modelo quando usar a ação. Seja claro: é com base
	// nisso que ele decide.
	Description string
	Params      []Param
}

// Param é um parâmetro de texto de uma ação.
type Param struct {
	Name        string
	Description string
}

// ActionCall é a ação que o modelo pediu.
type ActionCall struct {
	Name string
	// Args tem só os parâmetros declarados na ação e preenchidos pelo modelo.
	Args map[string]string
}

// Result é a resposta do modelo para uma mensagem.
type Result struct {
	// Reply é o texto da resposta ao usuário.
	Reply string
	// Action é a ação do catálogo que a mensagem pede, ou nil se nenhuma.
	Action *ActionCall
}

// actionResponse é o JSON que o modelo devolve quando há catálogo.
type actionResponse struct {
	Acao       *string            `json:"acao"`
	Parametros map[string]*string `json:"parametros"`
	Resposta   string             `json:"resposta"`
}

// catalogPrompt explica o catálogo ao modelo. Vai como mensagem de sistema
// logo depois das skills, em toda chamada.
func catalogPrompt(catalog []Action) string {
	var sb strings.Builder
	sb.WriteString("# Catálogo de ações\n\n")
	sb.WriteString("Além de conversar, você pode executar as ações abaixo. Responda sempre em JSON:\n\n")
	sb.WriteString("- \"acao\": o nome da ação, se a ÚLTIMA mensagem pedir claramente uma delas; senão, null.\n")
	sb.WriteString("- \"parametros\": os valores que a ação precisa, tirados das mensagens; null no que não se aplica. Nunca invente valores (links, nomes...).\n")
	sb.WriteString("- \"resposta\": o que você diria ao usuário.\n\n")
	sb.WriteString("Ações:\n")
	for _, a := range catalog {
		fmt.Fprintf(&sb, "- %s: %s", a.Name, a.Description)
		if len(a.Params) > 0 {
			params := make([]string, len(a.Params))
			for i, p := range a.Params {
				params[i] = fmt.Sprintf("%s (%s)", p.Name, p.Description)
			}
			fmt.Fprintf(&sb, " Parâmetros: %s.", strings.Join(params, "; "))
		}
		sb.WriteString("\n")
	}
	return strings.TrimSpace(sb.String())
}

// catalogSchema é o JSON Schema que o Ollama usa para forçar o formato da
// resposta: "acao" só pode ser um nome do catálogo ou null.
func catalogSchema(catalog []Action) map[string]any {
	names := make([]any, 0, len(catalog)+1)
	params := map[string]any{}
	var paramNames []string
	for _, a := range catalog {
		names = append(names, a.Name)
		for _, p := range a.Params {
			if _, seen := params[p.Name]; !seen {
				params[p.Name] = map[string]any{"type": []string{"string", "null"}}
				paramNames = append(paramNames, p.Name)
			}
		}
	}
	names = append(names, nil)

	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"acao": map[string]any{"type": []string{"string", "null"}, "enum": names},
			"parametros": map[string]any{
				"type":       "object",
				"properties": params,
				"required":   paramNames,
			},
			"resposta": map[string]any{"type": "string"},
		},
		"required": []string{"acao", "parametros", "resposta"},
	}
}

// parseActionResponse lê o JSON do modelo. Ações fora do catálogo e
// parâmetros não declarados são descartados.
func parseActionResponse(raw string, catalog []Action) (Result, error) {
	var resp actionResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return Result{}, fmt.Errorf("resposta do modelo não é o JSON esperado: %w", err)
	}
	res := Result{Reply: strings.TrimSpace(resp.Resposta)}

	if resp.Acao == nil {
		return res, nil
	}
	for _, a := range catalog {
		if a.Name != *resp.Acao {
			continue
		}
		call := &ActionCall{Name: a.Name, Args: map[string]string{}}
		for _, p := range a.Params {
			if v := resp.Parametros[p.Name]; v != nil && strings.TrimSpace(*v) != "" {
				call.Args[p.Name] = strings.TrimSpace(*v)
			}
		}
		res.Action = call
		return res, nil
	}
	return res, nil // ação desconhecida: trata como conversa
}
