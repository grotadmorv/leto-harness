package tool

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

type WriteFile struct{ Workspace *Workspace }

var _ agent.Tool = WriteFile{}

func (WriteFile) Spec() agent.ToolSpec {
	return agent.ToolSpec{
		Name:        "write_file",
		Description: "Create a new text file. Fails if it exists: use edit_file instead.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"content":{"type":"string"}},"required":["path","content"]}`),
	}
}

func (t WriteFile) Plan(args string) (agent.Operation, error) {
	var in struct {
		Path    string  `json:"path"`
		Content *string `json:"content"`
	}
	if err := decode(args, &in); err != nil {
		return agent.Operation{}, err
	}
	if in.Content == nil {
		return agent.Operation{}, errors.New("content is required")
	}
	if err := checkText(*in.Content); err != nil {
		return agent.Operation{}, err
	}
	name, err := t.Workspace.resolve(in.Path)
	if err != nil {
		return agent.Operation{}, err
	}
	if _, err := t.Workspace.root.Lstat(name); err == nil {
		return agent.Operation{}, errors.New("file already exists: use edit_file")
	}
	return agent.Operation{
		Access:  policy.Request{Action: policy.WriteFile, Resource: filepath.ToSlash(name)},
		Preview: prefixLines("+ ", *in.Content),
		Run: func(context.Context) (string, error) {
			return "created", t.Workspace.create(name, *in.Content)
		},
	}, nil
}
