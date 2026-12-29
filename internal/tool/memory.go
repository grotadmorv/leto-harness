package tool

import (
	"context"
	"encoding/json"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/memory"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

type Memory struct{ Store *memory.Store }

var _ agent.Tool = Memory{}

func (Memory) Spec() agent.ToolSpec {
	return agent.ToolSpec{
		Name:        "memory",
		Description: "Add or remove a one-line fact kept for later conversations. Use it when the user asks to remember or forget, or states a lasting preference or project convention. Never for secrets, task progress or what the files already say.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"action":{"type":"string","enum":["add","remove"]},"scope":{"type":"string","enum":["project","user"],"description":"user: every project"},"text":{"type":"string","description":"the fact, or for remove a part found in one entry"}},"required":["action","scope","text"]}`),
	}
}

func (t Memory) Plan(args string) (agent.Operation, error) {
	var in struct {
		Action memory.Operation `json:"action"`
		Scope  memory.Scope     `json:"scope"`
		Text   string           `json:"text"`
	}
	if err := decode(args, &in); err != nil {
		return agent.Operation{}, err
	}
	change, err := t.Store.Prepare(memory.Change{Scope: in.Scope, Operation: in.Action, Entry: in.Text})
	if err != nil {
		return agent.Operation{}, err
	}
	return agent.Operation{
		Access: policy.Request{Action: policy.Remember, Resource: string(change.Scope) + ": " + string(change.Operation) + " " + change.Entry},
		Run: func(context.Context) (string, error) {
			return "saved", t.Store.Apply(change)
		},
	}, nil
}
