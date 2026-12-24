package agent

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

type Action struct {
	Name        string
	Description string
	Params      []Param
}

type Param struct {
	Name        string
	Description string
}

type ActionCall struct {
	Name string
	Args map[string]string
}

type Request struct {
	History   []Turn
	Question  Turn
	Mentioned bool
	Catalog   []Action
}

type Result struct {
	WorthResponse bool
	Reply         string
	Action        *ActionCall
}

type modelResponse struct {
	WorthResponse *bool              `json:"worthResponse"`
	Acao          *string            `json:"acao"`
	Parametros    map[string]*string `json:"parametros"`
	Resposta      string             `json:"resposta"`
}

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
		if len(req.Catalog) > 0 {
			sb.WriteString("Um pedido claro de uma ação do catálogo também é direcionado a você, mesmo sem citar seu nome. ")
			sb.WriteString("Comentários sobre música e pedidos já atendidos no histórico não são um novo pedido: \"acao\": null.\n")
		}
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
				{"type", []string{"object", "null"}},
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
	if resp.Acao == nil {
		return res, nil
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
	return res, nil
}
