package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

type EditFile struct{ Workspace *Workspace }

var _ agent.Tool = EditFile{}

func (EditFile) Spec() agent.ToolSpec {
	return agent.ToolSpec{
		Name:        "edit_file",
		Description: "Replace text in a file. old must match exactly once.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"old":{"type":"string"},"new":{"type":"string"}},"required":["path","old","new"]}`),
	}
}

func (t EditFile) Plan(args string) (agent.Operation, error) {
	var in struct {
		Path string  `json:"path"`
		Old  string  `json:"old"`
		New  *string `json:"new"`
	}
	if err := decode(args, &in); err != nil {
		return agent.Operation{}, err
	}
	if in.Old == "" || in.New == nil || in.Old == *in.New {
		return agent.Operation{}, errors.New("old and new are required and must differ")
	}
	name, err := t.Workspace.resolve(in.Path)
	if err != nil {
		return agent.Operation{}, err
	}
	return agent.Operation{
		Access:  policy.Request{Action: policy.WriteFile, Resource: filepath.ToSlash(name)},
		Preview: prefixLines("- ", in.Old) + prefixLines("+ ", *in.New),
		Run: func(context.Context) (string, error) {
			before, err := t.Workspace.readText(name)
			if err != nil {
				return "", err
			}
			if n := strings.Count(before, in.Old); n != 1 {
				return "", fmt.Errorf("old matches %d times, it must match exactly once", n)
			}
			after := strings.Replace(before, in.Old, *in.New, 1)
			if err := checkText(after); err != nil {
				return "", err
			}
			return "edited", t.Workspace.replace(name, after)
		},
	}, nil
}
