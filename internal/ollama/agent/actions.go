package agent

import (
	"bytes"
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

// Request é uma mensagem para o modelo responder.
type Request struct {
	// History são as mensagens anteriores do canal, da mais antiga à mais recente.
	History []Turn
	// Question é a mensagem a responder.
	Question Turn
	// Mentioned diz se a mensagem marcou o bot. Se marcou, ele sempre
	// responde (WorthResponse = true). Se não marcou (mensagem logo depois de
	// uma conversa com o bot), o modelo decide se ela é para ele.
	Mentioned bool
	// Catalog são as ações que o modelo pode pedir. Vazio = só texto.
	Catalog []Action
}

// Result é a resposta do modelo para uma mensagem.
type Result struct {
	// WorthResponse diz se o bot deve responder. Sempre true quando ele foi
	// marcado.
	WorthResponse bool
	// Reply é o texto da resposta ao usuário.
	Reply string
	// Action é a ação do catálogo que a mensagem pede, ou nil se nenhuma.
	Action *ActionCall
}

// modelResponse é o JSON que o modelo devolve.
type modelResponse struct {
	WorthResponse *bool              `json:"worthResponse"`
	Acao          *string            `json:"acao"`
	Parametros    map[string]*string `json:"parametros"`
	Resposta      string             `json:"resposta"`
}

// responsePrompt explica ao modelo o formato da resposta e, se houver, o
// catálogo. Vai como mensagem de sistema logo depois das skills.
func responsePrompt(req Request) string {
	var sb strings.Builder
	sb.WriteString("# Formato da resposta\n\n")
	sb.WriteString("Responda sempre em JSON com os campos:\n\n")
	sb.WriteString("- \"resposta\": o que você diria ao usuário.\n")
	sb.WriteString("- \"worthResponse\": se você deve responder a última mensagem.\n")
	if len(req.Catalog) > 0 {
		sb.WriteString("- \"acao\": o nome de uma ação do catálogo abaixo, ou null.\n")
		sb.WriteString("- \"parametros\": os valores que a ação precisa, tirados das mensagens; null no que não se aplica. Nunca invente valores (links, nomes...).\n")
	}
	sb.WriteString("\n")

	if req.Mentioned {
		sb.WriteString("Você foi marcado na última mensagem, então \"worthResponse\" é sempre true.\n")
	} else {
		sb.WriteString("A última mensagem NÃO te marcou: ela chegou logo depois de você conversar neste canal. ")
		sb.WriteString("Use \"worthResponse\": true só se ela for direcionada a você: fala com você, responde ou comenta algo que você disse, te faz uma pergunta ou cita seu nome. ")
		sb.WriteString("Se for conversa entre outras pessoas, use false e deixe \"resposta\" vazia. ")
		sb.WriteString("Aqui você só pode responder com texto. Se pedirem algo que você faz quando é marcado (como tocar música), explique que precisam te marcar no pedido.\n")
	}

	if len(req.Catalog) > 0 {
		sb.WriteString("\n# Catálogo de ações\n\n")
		sb.WriteString("Além de conversar, você pode executar as ações abaixo. ")
		sb.WriteString("Preencha \"acao\" só se a ÚLTIMA mensagem pedir claramente uma delas. ")
		sb.WriteString("Perguntas, conversa e pedidos que não estão na lista: \"acao\": null.\n\n")
		sb.WriteString("Ações:\n")
		for _, a := range req.Catalog {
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
	}
	return strings.TrimSpace(sb.String())
}

// responseSchema é o JSON Schema que o Ollama usa para forçar o formato da
// resposta: worthResponse só pode ser true quando o bot foi marcado, e
// "acao" só pode ser um nome do catálogo ou null.
//
// A ORDEM dos campos importa: o modelo gera o JSON nessa ordem, e decide
// melhor DEPOIS de escrever a resposta. Com "acao" primeiro, ele escolhia
// tocar_musica para perguntas comuns em ~40% das vezes; com "worthResponse"
// primeiro, ignorava mensagens que eram para ele. Por isso "resposta" vem
// antes das decisões.
func responseSchema(req Request) orderedObject {
	worth := orderedObject{{"type", "boolean"}}
	if req.Mentioned {
		worth = append(worth, kv{"enum", []any{true}})
	}
	props := orderedObject{
		{"resposta", orderedObject{{"type", "string"}}},
		{"worthResponse", worth},
	}
	required := []string{"resposta", "worthResponse"}

	if len(req.Catalog) > 0 {
		names := make([]any, 0, len(req.Catalog)+1)
		params := map[string]any{}
		var paramNames []string
		for _, a := range req.Catalog {
			names = append(names, a.Name)
			for _, p := range a.Params {
				if _, seen := params[p.Name]; !seen {
					params[p.Name] = map[string]any{"type": []string{"string", "null"}}
					paramNames = append(paramNames, p.Name)
				}
			}
		}
		names = append(names, nil)
		props = append(props,
			kv{"acao", orderedObject{{"type", []string{"string", "null"}}, {"enum", names}}},
			kv{"parametros", orderedObject{
				{"type", "object"},
				{"properties", params},
				{"required", paramNames},
			}},
		)
		required = append(required, "acao", "parametros")
	}

	return orderedObject{
		{"type", "object"},
		{"properties", props},
		{"required", required},
	}
}

// orderedObject é um objeto JSON que mantém a ordem das chaves (um map do
// Go seria serializado em ordem alfabética).
type orderedObject []kv

type kv struct {
	Key   string
	Value any
}

func (o orderedObject) MarshalJSON() ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteByte('{')
	for i, p := range o {
		if i > 0 {
			buf.WriteByte(',')
		}
		key, err := json.Marshal(p.Key)
		if err != nil {
			return nil, err
		}
		val, err := json.Marshal(p.Value)
		if err != nil {
			return nil, err
		}
		buf.Write(key)
		buf.WriteByte(':')
		buf.Write(val)
	}
	buf.WriteByte('}')
	return buf.Bytes(), nil
}

// parseResponse lê o JSON do modelo. Quando o bot foi marcado,
// WorthResponse é sempre true. Ações só valem se a mensagem marcou o bot e
// estão no catálogo; parâmetros não declarados são descartados.
func parseResponse(raw string, req Request) (Result, error) {
	var resp modelResponse
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		return Result{}, fmt.Errorf("resposta do modelo não é o JSON esperado: %w", err)
	}
	res := Result{
		WorthResponse: req.Mentioned || (resp.WorthResponse != nil && *resp.WorthResponse),
		Reply:         strings.TrimSpace(resp.Resposta),
	}
	if !res.WorthResponse {
		return Result{}, nil
	}
	if !req.Mentioned || resp.Acao == nil {
		return res, nil // sem menção, só texto
	}

	for _, a := range req.Catalog {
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
