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
	Args map[string][]string
}

type Link struct {
	URL    string
	Author string
}

type Request struct {
	History   []Turn
	Links     []Link
	Question  Turn
	Mentioned bool
	Named     bool
	Catalog   []Action
}

type Result struct {
	WorthResponse bool
	Reply         string
	Action        *ActionCall
}

type modelResponse struct {
	WorthResponse *bool               `json:"worthResponse"`
	Acao          *string             `json:"acao"`
	Parametros    map[string][]string `json:"parametros"`
	Resposta      string              `json:"resposta"`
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
					params[p.Name] = map[string]any{"type": []string{"array", "null"}, "items": map[string]any{"type": "string"}}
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
		call := &ActionCall{Name: a.Name, Args: map[string][]string{}}
		for _, p := range a.Params {
			for _, v := range resp.Parametros[p.Name] {
				if v = strings.TrimSpace(v); v != "" {
					call.Args[p.Name] = append(call.Args[p.Name], v)
				}
			}
		}
		res.Action = call
		return res, nil
	}
	return res, nil
}
