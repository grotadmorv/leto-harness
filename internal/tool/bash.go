package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/policy"
	"github.com/grotadmorv/leto-harness/internal/sandbox"
)

const maxCommand = 16 << 10

type Bash struct{ Sandbox *sandbox.Sandbox }

var _ agent.Tool = Bash{}

func (Bash) Spec() agent.ToolSpec {
	return agent.ToolSpec{
		Name:        "bash",
		Description: "Run a shell command in the workspace (Alpine busybox sh, no network, no git). GNU-only options such as find -printf do not exist: use stat -c, wc, awk. Files are read-only unless write is true. State is not kept between calls.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"command":{"type":"string"},"write":{"type":"boolean","description":"true only to change files, the user must approve"}},"required":["command"]}`),
	}
}

func (t Bash) Plan(args string) (agent.Operation, error) {
	var in struct {
		Command string `json:"command"`
		Write   bool   `json:"write"`
	}
	if err := decode(args, &in); err != nil {
		return agent.Operation{}, err
	}
	if strings.TrimSpace(in.Command) == "" {
		return agent.Operation{}, errors.New("command is required")
	}
	if len(in.Command) > maxCommand {
		return agent.Operation{}, errors.New("command is larger than 16 KiB")
	}
	if err := checkText(in.Command); err != nil {
		return agent.Operation{}, err
	}
	action := policy.Explore
	if in.Write {
		action = policy.Execute
	}
	return agent.Operation{
		Access: policy.Request{Action: action, Resource: in.Command},
		Run: func(ctx context.Context) (string, error) {
			r, err := t.Sandbox.Exec(ctx, in.Command, in.Write)
			if err != nil {
				return "", err
			}
			return report(r), nil
		},
	}, nil
}

func report(r sandbox.Result) string {
	switch {
	case r.Stopped != "":
		return r.Output + "\n[stopped: " + r.Stopped + "]"
	case r.ExitCode != 0:
		return fmt.Sprintf("%s\n[exit %d]", r.Output, r.ExitCode)
	case r.Output == "":
		return "[no output]"
	}
	return r.Output
}
