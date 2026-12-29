package agent

import (
	"context"
	"errors"
	"io"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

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
		policy.Rule{ID: "ask", Effect: policy.Ask, Actions: []policy.Action{policy.WriteFile}, Pattern: "*"},
	)
	if err != nil {
		t.Fatal(err)
	}
	m, e := &scriptedModel{replies: replies}, &echoTool{}
	return &Agent{Model: m, Tools: []Tool{e}, Policy: p, Limits: Limits{Steps: 4, OutputTokens: 100, FreshTokens: 1000}}, m, e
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
	a.Limits.FreshTokens = 20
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

type probeTool struct {
	name     string
	action   policy.Action
	parallel bool
	run      func() error
}

func (p probeTool) Spec() ToolSpec { return ToolSpec{Name: p.name, Parallel: p.parallel} }

func (p probeTool) Plan(args string) (Operation, error) {
	return Operation{
		Access:  policy.Request{Action: p.action, Resource: args},
		Preview: "preview " + args,
		Run:     func(context.Context) (string, error) { return args, p.run() },
	}, nil
}

type approverFunc func(Approval) (Answer, error)

func (f approverFunc) Approve(_ context.Context, r Approval) (Answer, error) { return f(r) }

func final() Completion {
	return Completion{Message: message.NewText(message.Assistant, "done"), Finish: FinishStop}
}

func TestReadsRunTogether(t *testing.T) {
	a, m, _ := newAgent(t, calls(
		message.ToolCall{ID: "1", Name: "read", Args: "a"},
		message.ToolCall{ID: "2", Name: "read", Args: "b"},
	), final())
	arrived := make(chan struct{}, 2)
	both := make(chan struct{})
	go func() {
		<-arrived
		<-arrived
		close(both)
	}()
	a.Tools = []Tool{probeTool{"read", policy.ReadFile, true, func() error {
		arrived <- struct{}{}
		select {
		case <-both:
			return nil
		case <-time.After(5 * time.Second):
			return errors.New("ran alone")
		}
	}}}
	if _, err := a.Run(t.Context(), question, ignore); err != nil {
		t.Fatal(err)
	}
	want := []message.Part{
		message.ToolResult{CallID: "1", Outcome: message.OK, Content: "a"},
		message.ToolResult{CallID: "2", Outcome: message.OK, Content: "b"},
	}
	if got := m.requests[1].Messages[2].Parts; !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestWritesRunAlone(t *testing.T) {
	a, _, _ := newAgent(t, calls(
		message.ToolCall{ID: "1", Name: "write", Args: "a"},
		message.ToolCall{ID: "2", Name: "write", Args: "b"},
		message.ToolCall{ID: "3", Name: "read", Args: "c"},
	), final())
	var running, overlaps atomic.Int32
	run := func() error {
		if running.Add(1) > 1 {
			overlaps.Add(1)
		}
		time.Sleep(5 * time.Millisecond)
		running.Add(-1)
		return nil
	}
	a.Tools = []Tool{
		probeTool{"write", policy.WriteFile, false, run},
		probeTool{"read", policy.ReadFile, true, run},
	}
	a.Approver = approverFunc(func(Approval) (Answer, error) { return AllowOnce, nil })
	if _, err := a.Run(t.Context(), question, ignore); err != nil {
		t.Fatal(err)
	}
	if n := overlaps.Load(); n != 0 {
		t.Errorf("%d operations overlapped a write", n)
	}
}

func TestApproval(t *testing.T) {
	for name, c := range map[string]struct {
		approver Approver
		want     message.Outcome
		err      error
	}{
		"accepted": {approverFunc(func(r Approval) (Answer, error) {
			if r.Tool == "write" && r.Access.Resource == "a" && r.Preview == "preview a" {
				return AllowOnce, nil
			}
			return Refuse, nil
		}), message.OK, nil},
		"refused":   {approverFunc(func(Approval) (Answer, error) { return Refuse, nil }), message.Denied, nil},
		"closed":    {approverFunc(func(Approval) (Answer, error) { return AllowOnce, io.EOF }), "", ErrNoApproval},
		"cancelled": {approverFunc(func(Approval) (Answer, error) { return AllowOnce, context.Canceled }), "", context.Canceled},
		"nobody":    {nil, "", ErrNoApproval},
	} {
		a, m, _ := newAgent(t, calls(message.ToolCall{ID: "1", Name: "write", Args: "a"}), final())
		runs := 0
		a.Tools = []Tool{probeTool{"write", policy.WriteFile, false, func() error { runs++; return nil }}}
		a.Approver = c.approver
		_, err := a.Run(t.Context(), question, ignore)
		if !errors.Is(err, c.err) {
			t.Errorf("%s: got error %v, want %v", name, err, c.err)
		}
		if ran := runs == 1; ran != (c.want == message.OK) {
			t.Errorf("%s: tool ran %d times", name, runs)
		}
		if c.err != nil {
			if len(m.requests) != 1 {
				t.Errorf("%s: %d model calls, want 1", name, len(m.requests))
			}
			continue
		}
		if got := m.requests[1].Messages[2].Parts[0].(message.ToolResult); got.Outcome != c.want {
			t.Errorf("%s: got %+v", name, got)
		}
	}
}

func TestSessionApprovalCoversTheSameRequestOnly(t *testing.T) {
	write := func(id, args string) message.ToolCall {
		return message.ToolCall{ID: id, Name: "write", Args: args}
	}
	a, _, _ := newAgent(t, calls(write("1", "a"), write("2", "a"), write("3", "b")), calls(write("4", "a")), final())
	runs := 0
	a.Tools = []Tool{probeTool{"write", policy.WriteFile, false, func() error { runs++; return nil }}}
	var asked []string
	a.Approver = approverFunc(func(r Approval) (Answer, error) {
		asked = append(asked, r.Access.Resource)
		return AllowSession, nil
	})
	if _, err := a.Run(t.Context(), question, ignore); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(asked, []string{"a", "b"}) || runs != 4 {
		t.Errorf("asked %v, ran %d times", asked, runs)
	}
}

func TestEveryCallIsAnsweredWhenATurnStops(t *testing.T) {
	a, _, _ := newAgent(t, calls(
		message.ToolCall{ID: "1", Name: "echo", Args: "a"},
		message.ToolCall{ID: "2", Name: "write", Args: "b"},
		message.ToolCall{ID: "3", Name: "echo", Args: "c"},
	))
	a.Tools = append(a.Tools, probeTool{"write", policy.WriteFile, false, func() error { return nil }})
	turn, err := a.Run(t.Context(), question, ignore)
	if !errors.Is(err, ErrNoApproval) {
		t.Fatal(err)
	}
	want := []message.Part{
		message.ToolResult{CallID: "1", Outcome: message.OK, Content: "got a"},
		message.ToolResult{CallID: "2", Outcome: message.Failed, Content: "not run"},
		message.ToolResult{CallID: "3", Outcome: message.Failed, Content: "not run"},
	}
	if got := turn.Messages[len(turn.Messages)-1].Parts; !slices.Equal(got, want) {
		t.Errorf("got %+v", got)
	}
}

func TestCachedTokensDoNotSpendTheBudget(t *testing.T) {
	first := calls(message.ToolCall{ID: "1", Name: "echo", Args: "a"})
	first.Usage = Usage{Input: 5000, Cached: 4900, Output: 10}
	a, _, _ := newAgent(t, first, final())
	if _, err := a.Run(t.Context(), question, ignore); err != nil {
		t.Error(err)
	}
}

func TestSummarizeReusesThePrefix(t *testing.T) {
	a, m, _ := newAgent(t, final(), final(), calls(message.ToolCall{ID: "1", Name: "echo"}))
	if _, err := a.Run(t.Context(), question, ignore); err != nil {
		t.Fatal(err)
	}
	if got, _, err := a.Summarize(t.Context(), question); got != "done" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	summary := m.requests[1]
	if !reflect.DeepEqual(m.requests[0], summary) {
		t.Errorf("prefix differs:\n%+v\n%+v", m.requests[0], summary)
	}
	if _, _, err := a.Summarize(t.Context(), question); !errors.Is(err, ErrNoSummary) {
		t.Errorf("tool call taken as a summary: %v", err)
	}
}
