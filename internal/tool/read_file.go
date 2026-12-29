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

const (
	maxReadLines = 200
	maxReadBytes = 8 << 10
)

type ReadFile struct{ Workspace *Workspace }

var _ agent.Tool = ReadFile{}

func (ReadFile) Spec() agent.ToolSpec {
	return agent.ToolSpec{
		Name:        "read_file",
		Description: "Read a workspace text file, 200 lines at most. The first line gives the range and total.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"start":{"type":"integer","description":"first line, default 1"}},"required":["path"]}`),
		Parallel:    true,
	}
}

func (t ReadFile) Plan(args string) (agent.Operation, error) {
	in := struct {
		Path  string `json:"path"`
		Start int    `json:"start"`
	}{Start: 1}
	if err := decode(args, &in); err != nil {
		return agent.Operation{}, err
	}
	if in.Start < 1 {
		return agent.Operation{}, errors.New("start must be at least 1")
	}
	name, err := t.Workspace.resolve(in.Path)
	if err != nil {
		return agent.Operation{}, err
	}
	return agent.Operation{
		Access: policy.Request{Action: policy.ReadFile, Resource: filepath.ToSlash(name)},
		Run: func(context.Context) (string, error) {
			text, err := t.Workspace.readText(name)
			if err != nil {
				return "", err
			}
			return window(text, in.Start)
		},
	}, nil
}

func window(text string, start int) (string, error) {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return "empty file", nil
	}
	if start > len(lines) {
		return "", fmt.Errorf("start is past the end: the file has %d lines", len(lines))
	}
	var b strings.Builder
	end := start - 1
	for end < len(lines) && end < start-1+maxReadLines && b.Len()+len(lines[end]) <= maxReadBytes {
		b.WriteString(lines[end])
		end++
	}
	if end == start-1 {
		return "", fmt.Errorf("line %d is longer than %d bytes", start, maxReadBytes)
	}
	return fmt.Sprintf("lines %d-%d of %d\n%s", start, end, len(lines), b.String()), nil
}
