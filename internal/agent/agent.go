package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/grotadmorv/leto-harness/internal/message"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

var (
	ErrMaxSteps   = errors.New("agent: step limit reached")
	ErrBudget     = errors.New("agent: token budget spent")
	ErrTruncated  = errors.New("agent: tool call cut by the output limit")
	ErrNoApproval = errors.New("agent: approval needed but nobody can answer")
)

func IsLimit(err error) bool { return errors.Is(err, ErrMaxSteps) || errors.Is(err, ErrBudget) }

type Tool interface {
	Spec() ToolSpec
	Plan(args string) (Operation, error)
}

type Spender interface{ TakeUsage() Usage }

type Operation struct {
	Access  policy.Request
	Preview string
	Run     func(ctx context.Context) (string, error)
}

type Approver interface {
	Approve(ctx context.Context, req Approval) (Answer, error)
}

type Answer int

const (
	Refuse Answer = iota
	AllowOnce
	AllowSession
)

type Approval struct {
	Tool    string
	Access  policy.Request
	Preview string
}

const maxParallel = 4

type Limits struct {
	Steps        int
	OutputTokens int
	FreshTokens  int
}

type Agent struct {
	Session   string
	Model     Model
	ModelName string
	Tools     []Tool
	Policy    *policy.Engine
	Approver  Approver
	granted   map[policy.Request]bool
	Limits    Limits
}

type Turn struct {
	Messages []message.Message
	Finish   Finish
	Usage    Usage
	Context  int
}

func (a *Agent) Run(ctx context.Context, history []message.Message, emit func(Event)) (Turn, error) {
	turn := Turn{Messages: slices.Clone(history)}
	for range a.Limits.Steps {
		if turn.Usage.Fresh() >= a.Limits.FreshTokens {
			return turn, ErrBudget
		}
		done, err := a.Model.Stream(ctx, a.request(turn.Messages), emit)
		if err != nil {
			return turn, err
		}
		turn.Usage = turn.Usage.Add(done.Usage)
		turn.Finish = done.Finish
		turn.Context = done.Usage.Total()

		calls := done.Message.ToolCalls()
		if len(calls) > 0 && (done.Finish == FinishLength || done.Finish == FinishFiltered) {
			return turn, ErrTruncated
		}
		turn.Messages = append(turn.Messages, done.Message)
		if len(calls) == 0 {
			return turn, nil
		}

		results := message.Message{Role: message.Tool}
		for len(calls) > 0 {
			n := a.batchSize(calls)
			batch, err := a.runBatch(ctx, calls[:n], emit)
			turn.Usage = turn.Usage.Add(a.delegatedUsage())
			if err != nil {
				for _, c := range calls {
					results.Parts = append(results.Parts, message.ToolResult{CallID: c.ID, Outcome: message.Failed, Content: "not run"})
				}
				turn.Messages = append(turn.Messages, results)
				return turn, err
			}
			for _, r := range batch {
				results.Parts = append(results.Parts, r)
			}
			calls = calls[n:]
		}
		turn.Messages = append(turn.Messages, results)
		if err := ctx.Err(); err != nil {
			return turn, err
		}
	}
	return turn, ErrMaxSteps
}

func (a *Agent) delegatedUsage() Usage {
	var total Usage
	for _, t := range a.Tools {
		if s, ok := t.(Spender); ok {
			total = total.Add(s.TakeUsage())
		}
	}
	return total
}

func (a *Agent) tool(name string) Tool {
	for _, t := range a.Tools {
		if t.Spec().Name == name {
			return t
		}
	}
	return nil
}

func (a *Agent) batchSize(calls []message.ToolCall) int {
	n := 0
	for n < len(calls) {
		if t := a.tool(calls[n].Name); t == nil || !t.Spec().Parallel {
			break
		}
		n++
	}
	return max(n, 1)
}

func (a *Agent) runBatch(ctx context.Context, calls []message.ToolCall, emit func(Event)) ([]message.ToolResult, error) {
	results := make([]message.ToolResult, len(calls))
	runs := make([]func(context.Context) (string, error), len(calls))
	for i, c := range calls {
		emit(ToolStarted{Call: c})
		var err error
		if runs[i], results[i], err = a.authorize(ctx, c); err != nil {
			return nil, err
		}
	}

	var wg sync.WaitGroup
	slots := make(chan struct{}, maxParallel)
	for i, run := range runs {
		if run == nil {
			continue
		}
		wg.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			results[i] = perform(ctx, calls[i].ID, run)
		})
	}
	wg.Wait()

	for i, c := range calls {
		emit(ToolFinished{Call: c, Result: results[i]})
	}
	return results, nil
}

func (a *Agent) authorize(ctx context.Context, c message.ToolCall) (func(context.Context) (string, error), message.ToolResult, error) {
	stop := func(o message.Outcome, format string, args ...any) (func(context.Context) (string, error), message.ToolResult, error) {
		return nil, message.ToolResult{CallID: c.ID, Outcome: o, Content: fmt.Sprintf(format, args...)}, nil
	}
	t := a.tool(c.Name)
	if t == nil {
		return stop(message.Failed, "unknown tool %q", c.Name)
	}
	op, err := t.Plan(c.Args)
	if err != nil {
		return stop(message.Failed, "%v", err)
	}
	d := a.Policy.Decide(op.Access)
	switch d.Effect {
	case policy.Allow:
		return op.Run, message.ToolResult{}, nil
	case policy.Ask:
		if a.granted[op.Access] {
			return op.Run, message.ToolResult{}, nil
		}
		if a.Approver == nil {
			return nil, message.ToolResult{}, fmt.Errorf("%w: %s on %s", ErrNoApproval, op.Access.Action, op.Access.Resource)
		}
		answer, err := a.Approver.Approve(ctx, Approval{Tool: c.Name, Access: op.Access, Preview: op.Preview})
		if err != nil {
			return nil, message.ToolResult{}, fmt.Errorf("%w: %w", ErrNoApproval, err)
		}
		switch answer {
		case AllowOnce:
		case AllowSession:
			if a.granted == nil {
				a.granted = map[policy.Request]bool{}
			}
			a.granted[op.Access] = true
		default:
			return stop(message.Denied, "the user refused %s on %s, do not retry", op.Access.Action, op.Access.Resource)
		}
		return op.Run, message.ToolResult{}, nil
	default:
		return stop(message.Denied, "%s on %s (rule %s)", op.Access.Action, op.Access.Resource, d.Rule)
	}
}

func perform(ctx context.Context, callID string, run func(context.Context) (string, error)) message.ToolResult {
	if err := ctx.Err(); err != nil {
		return message.ToolResult{CallID: callID, Outcome: message.Failed, Content: err.Error()}
	}
	out, err := run(ctx)
	if err != nil {
		return message.ToolResult{CallID: callID, Outcome: message.Failed, Content: err.Error()}
	}
	return message.ToolResult{CallID: callID, Outcome: message.OK, Content: out}
}
