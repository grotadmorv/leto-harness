package agent

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/grotadmorv/leto-harness/internal/message"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

var (
	ErrMaxSteps  = errors.New("agent: step limit reached")
	ErrBudget    = errors.New("agent: token budget spent")
	ErrTruncated = errors.New("agent: tool call cut by the output limit")
)

type Tool interface {
	Spec() ToolSpec
	Plan(args string) (Operation, error)
}

type Operation struct {
	Access policy.Request
	Run    func(ctx context.Context) (string, error)
}

type Limits struct {
	Steps        int
	OutputTokens int
	TotalTokens  int
}

type Agent struct {
	Model     Model
	ModelName string
	Tools     []Tool
	Policy    *policy.Engine
	Limits    Limits
}

type Turn struct {
	Messages []message.Message
	Finish   Finish
	Usage    Usage
}

func (a *Agent) Run(ctx context.Context, history []message.Message, emit func(Event)) (Turn, error) {
	turn := Turn{Messages: slices.Clone(history)}
	specs := make([]ToolSpec, len(a.Tools))
	for i, t := range a.Tools {
		specs[i] = t.Spec()
	}
	for range a.Limits.Steps {
		if turn.Usage.Total() >= a.Limits.TotalTokens {
			return turn, ErrBudget
		}
		done, err := a.Model.Stream(ctx, Request{
			Model:     a.ModelName,
			Messages:  turn.Messages,
			Tools:     specs,
			MaxTokens: a.Limits.OutputTokens,
		}, emit)
		if err != nil {
			return turn, err
		}
		turn.Usage = turn.Usage.Add(done.Usage)
		turn.Finish = done.Finish

		calls := done.Message.ToolCalls()
		if len(calls) > 0 && (done.Finish == FinishLength || done.Finish == FinishFiltered) {
			return turn, ErrTruncated
		}
		turn.Messages = append(turn.Messages, done.Message)
		if len(calls) == 0 {
			return turn, nil
		}

		results := message.Message{Role: message.Tool}
		for _, c := range calls {
			emit(ToolStarted{Call: c})
			r := a.execute(ctx, c)
			emit(ToolFinished{Call: c, Result: r})
			results.Parts = append(results.Parts, r)
		}
		turn.Messages = append(turn.Messages, results)
		if err := ctx.Err(); err != nil {
			return turn, err
		}
	}
	return turn, ErrMaxSteps
}

func (a *Agent) execute(ctx context.Context, c message.ToolCall) message.ToolResult {
	result := func(o message.Outcome, content string) message.ToolResult {
		return message.ToolResult{CallID: c.ID, Outcome: o, Content: content}
	}
	i := slices.IndexFunc(a.Tools, func(t Tool) bool { return t.Spec().Name == c.Name })
	if i < 0 {
		return result(message.Failed, fmt.Sprintf("unknown tool %q", c.Name))
	}
	op, err := a.Tools[i].Plan(c.Args)
	if err != nil {
		return result(message.Failed, err.Error())
	}
	if d := a.Policy.Decide(op.Access); d.Effect != policy.Allow {
		return result(message.Denied, fmt.Sprintf("%s on %s (rule %s)", op.Access.Action, op.Access.Resource, d.Rule))
	}
	out, err := op.Run(ctx)
	if err != nil {
		return result(message.Failed, err.Error())
	}
	return result(message.OK, out)
}
