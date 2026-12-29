package tool

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/policy"
	"github.com/grotadmorv/leto-harness/internal/skill"
)

type Skill struct{ Skills []skill.Skill }

var _ agent.Tool = Skill{}

func (Skill) Spec() agent.ToolSpec {
	return agent.ToolSpec{
		Name:        "skill",
		Description: "Load the user's instructions for a kind of task, by skill name.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"name":{"type":"string"}},"required":["name"]}`),
		Parallel:    true,
	}
}

func (t Skill) Plan(args string) (agent.Operation, error) {
	var in struct {
		Name string `json:"name"`
	}
	if err := decode(args, &in); err != nil {
		return agent.Operation{}, err
	}
	for _, s := range t.Skills {
		if s.Name == in.Name {
			return agent.Operation{
				Access: policy.Request{Action: policy.ReadSkill, Resource: s.Name},
				Run:    func(context.Context) (string, error) { return s.Body, nil },
			}, nil
		}
	}
	return agent.Operation{}, fmt.Errorf("unknown skill %q", in.Name)
}
