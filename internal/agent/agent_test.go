package agent

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/message"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

type scriptedModel struct {
	replies  []Completion
	requests []Request
}

func (m *scriptedModel) Stream(_ context.Context, req Request, _ func(Event)) (Completion, error) {
	req.Messages = slices.Clone(req.Messages)
	m.requests = append(m.requests, req)
	return m.replies[min(len(m.requests), len(m.replies))-1], nil
}

type echoTool struct{ runs int }

func (*echoTool) Spec() ToolSpec { return ToolSpec{Name: "echo"} }

func (e *echoTool) Plan(args string) (Operation, error) {
	if args == "bad" {
		return Operation{}, errors.New("bad arguments")
	}
	return Operation{
		Access: policy.Request{Action: policy.ReadFile, Resource: args},
		Run:    func(context.Context) (string, error) { e.runs++; return "got " + args, nil },
	}, nil
}

func calls(cs ...message.ToolCall) Completion {
	m := message.Message{Role: message.Assistant}
	for _, c := range cs {
		m.Parts = append(m.Parts, c)
	}
	return Completion{Message: m, Finish: FinishTools, Usage: Usage{Input: 10, Output: 5}}
}

func newAgent(t *testing.T, replies ...Completion) (*Agent, *scriptedModel, *echoTool) {
	t.Helper()
	p, err := policy.New(
		policy.Rule{ID: "all", Effect: policy.Allow, Actions: []policy.Action{policy.ReadFile}, Pattern: "*"},
		policy.Rule{ID: "secret", Effect: policy.Deny, Actions: []policy.Action{policy.ReadFile}, Pattern: "secret"},
	)
	if err != nil {
		t.Fatal(err)
	}
	m, e := &scriptedModel{replies: replies}, &echoTool{}
	return &Agent{Model: m, Tools: []Tool{e}, Policy: p, Limits: Limits{Steps: 4, OutputTokens: 100, TotalTokens: 1000}}, m, e
}

var question = []message.Message{message.NewText(message.User, "hi")}

func ignore(Event) {}

func TestRunFeedsResultsBack(t *testing.T) {
	final := Completion{Message: message.NewText(message.Assistant, "done"), Finish: FinishStop, Usage: Usage{Input: 20, Output: 1}}
	a, m, e := newAgent(t, calls(
		message.ToolCall{ID: "1", Name: "echo", Args: "a"},
		message.ToolCall{ID: "2", Name: "echo", Args: "secret"},
		message.ToolCall{ID: "3", Name: "echo", Args: "bad"},
		message.ToolCall{ID: "4", Name: "nope"},
	), final)

	turn, err := a.Run(t.Context(), question, ignore)
	if err != nil {
		t.Fatal(err)
	}
	want := []message.Part{
		message.ToolResult{CallID: "1", Outcome: message.OK, Content: "got a"},
		message.ToolResult{CallID: "2", Outcome: message.Denied, Content: "fs.read on secret (rule secret)"},
		message.ToolResult{CallID: "3", Outcome: message.Failed, Content: "bad arguments"},
		message.ToolResult{CallID: "4", Outcome: message.Failed, Content: `unknown tool "nope"`},
	}
	if got := m.requests[1].Messages[2].Parts; !slices.Equal(got, want) {
		t.Errorf("results = %+v\nwant %+v", got, want)
	}
	if e.runs != 1 {
		t.Errorf("tool ran %d times, want 1", e.runs)
	}
	if turn.Usage.Total() != 36 || turn.Finish != FinishStop || len(turn.Messages) != 4 {
		t.Errorf("turn = %+v", turn)
	}
}

func TestRunLimits(t *testing.T) {
	loop := calls(message.ToolCall{ID: "1", Name: "echo", Args: "a"})

	a, m, _ := newAgent(t, loop)
	if _, err := a.Run(t.Context(), question, ignore); !errors.Is(err, ErrMaxSteps) || len(m.requests) != 4 {
		t.Errorf("steps: got %v after %d requests", err, len(m.requests))
	}

	a, m, _ = newAgent(t, loop)
	a.Limits.TotalTokens = 20
	if _, err := a.Run(t.Context(), question, ignore); !errors.Is(err, ErrBudget) || len(m.requests) != 2 {
		t.Errorf("budget: got %v after %d requests", err, len(m.requests))
	}
}

func TestRunNeverExecutesTruncatedCalls(t *testing.T) {
	cut := calls(message.ToolCall{ID: "1", Name: "echo", Args: "a"})
	cut.Finish = FinishLength
	a, _, e := newAgent(t, cut)
	if _, err := a.Run(t.Context(), question, ignore); !errors.Is(err, ErrTruncated) || e.runs != 0 {
		t.Errorf("got %v, tool ran %d times", err, e.runs)
	}
}
