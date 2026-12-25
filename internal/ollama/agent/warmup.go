package agent

import (
	"context"

	"foxy/internal/ollama/client"
)

func (a *Assistant) WarmUp(ctx context.Context, catalog []Action) error {
	prompts, err := a.warmUpPrompts(catalog)
	if err != nil {
		return err
	}
	for _, msgs := range prompts {
		if err := a.llm.Preload(ctx, msgs); err != nil {
			return err
		}
	}
	return nil
}

func (a *Assistant) warmUpPrompts(catalog []Action) ([][]client.Message, error) {
	question := Turn{Content: "oi"}
	fromUser, err := a.buildMessages(Request{Question: question, Catalog: catalog})
	if err != nil {
		return nil, err
	}
	fromBot, err := a.buildMessages(Request{
		History:  []Turn{{FromBot: true, Content: "oi"}},
		Question: question,
		Catalog:  catalog,
	})
	if err != nil {
		return nil, err
	}
	return [][]client.Message{fromUser, fromBot, decideMessages(nil, question), decideMessages([]Turn{question}, question)}, nil
}
