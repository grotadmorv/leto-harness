package explore

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

type model struct {
	replies  []agent.Completion
	requests []agent.Request
}

func (m *model) Stream(_ context.Context, r agent.Request, _ func(agent.Event)) (agent.Completion, error) {
	r.Messages = slices.Clone(r.Messages)
	m.requests = append(m.requests, r)
	if len(m.requests) > len(m.replies) {
		return agent.Completion{}, errors.New("down")
	}
	done := m.replies[len(m.requests)-1]
	done.Usage = agent.Usage{Input: 100, Output: 10}
	return done, nil
}

func say(text string) agent.Completion {
	return agent.Completion{Message: message.NewText(message.Assistant, text), Finish: agent.FinishStop}
}

func call(name, args string) agent.Completion {
	return agent.Completion{Finish: agent.FinishTools, Message: message.Message{Role: message.Assistant, Parts: []message.Part{message.ToolCall{ID: "1", Name: name, Args: args}}}}
}

type probe struct {
	name   string
	action policy.Action
	runs   int
}

func (p *probe) Spec() agent.ToolSpec { return agent.ToolSpec{Name: p.name} }

func (p *probe) Plan(args string) (agent.Operation, error) {
	return agent.Operation{Access: policy.Request{Action: p.action, Resource: args}, Run: func(context.Context) (string, error) {
		p.runs++
		return "long file content", nil
	}}, nil
}

func engine(t *testing.T) *policy.Engine {
	t.Helper()
	all := []policy.Action{policy.ReadFile, policy.WriteFile, policy.Execute, policy.Delegate}
	e, err := policy.New(policy.Rule{ID: "all", Effect: policy.Allow, Actions: all, Pattern: "*"})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func helper(t *testing.T, tools []agent.Tool, replies ...agent.Completion) (*Tool, *model) {
	t.Helper()
	m := &model{replies: replies}
	h, err := New(&agent.Agent{Model: m, Tools: tools, Policy: engine(t), Limits: agent.Limits{Steps: 2, OutputTokens: 50, FreshTokens: 1000}}, func(agent.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	return h, m
}

func TestOnlyTheAnswerReachesTheConversation(t *testing.T) {
	read := &probe{name: "read_file", action: policy.ReadFile}
	h, child := helper(t, []agent.Tool{read}, call("read_file", "a"), say("it is in a.go"))
	parent := &model{replies: []agent.Completion{call("explore", `{"task":"find it"}`), say("done")}}
	a := &agent.Agent{Model: parent, Tools: []agent.Tool{h}, Policy: engine(t), Limits: agent.Limits{Steps: 4, FreshTokens: 1000}}
	turn, err := a.Run(t.Context(), []message.Message{message.NewText(message.User, "secret plan")}, func(agent.Event) {})
	if err != nil {
		t.Fatal(err)
	}
	if got := turn.Messages[2].Parts[0].(message.ToolResult); got.Content != "it is in a.go" {
		t.Errorf("result = %+v", got)
	}
	if turn.Usage.Total() != 440 || turn.Context != 110 {
		t.Errorf("usage = %d, context = %d", turn.Usage.Total(), turn.Context)
	}
	if first := child.requests[0].Messages; len(first) != 2 || first[1].Text() != "find it" {
		t.Errorf("the helper received %+v", first)
	}
}

func TestHelperCannotChangeAnything(t *testing.T) {
	write, bash := &probe{name: "write_file", action: policy.WriteFile}, &probe{name: "bash", action: policy.Execute}
	h, m := helper(t, []agent.Tool{write, bash}, call("write_file", "a"), call("bash", "rm a"), say("nothing done"))
	if _, err := h.run(t.Context(), "delete a"); err != nil {
		t.Fatal(err)
	}
	if write.runs+bash.runs != 0 {
		t.Error("the helper changed the project")
	}
	if last := m.requests[2].Messages; !strings.HasPrefix(last[len(last)-1].Text(), "The step or token limit") {
		t.Errorf("no conclusion was requested: %+v", last)
	}
}

func TestLimitsAndFailures(t *testing.T) {
	read := &probe{name: "read_file", action: policy.ReadFile}
	h, _ := helper(t, []agent.Tool{read}, call("read_file", "a"), call("read_file", "b"), say("partial"))
	if got, err := h.run(t.Context(), "x"); got != "[incomplete: limit reached]\npartial" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := h.run(t.Context(), "x"); err == nil {
		t.Error("two explorations in the same reply")
	}
	if got := h.TakeUsage().Total(); got != 330 {
		t.Errorf("usage = %d, want 330", got)
	}
	if _, err := h.run(t.Context(), "x"); err == nil {
		t.Error("model failure hidden")
	}
	if _, err := h.Plan(`{"task":" "}`); err == nil {
		t.Error("empty task accepted")
	}
}
