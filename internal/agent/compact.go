package agent

import (
	"context"
	"errors"

	"github.com/grotadmorv/leto-harness/internal/message"
)

var ErrNoSummary = errors.New("agent: the model gave no usable summary")

func (a *Agent) Summarize(ctx context.Context, request []message.Message) (string, Usage, error) {
	done, err := a.Model.Stream(ctx, a.request(request), func(Event) {})
	if err != nil {
		return "", done.Usage, err
	}
	summary := done.Message.Text()
	if done.Finish != FinishStop || summary == "" || len(done.Message.ToolCalls()) > 0 {
		return "", done.Usage, ErrNoSummary
	}
	return summary, done.Usage, nil
}

func (a *Agent) request(messages []message.Message) Request {
	specs := make([]ToolSpec, len(a.Tools))
	for i, t := range a.Tools {
		specs[i] = t.Spec()
	}
	return Request{
		Session:   a.Session,
		Model:     a.ModelName,
		Messages:  messages,
		Tools:     specs,
		MaxTokens: a.Limits.OutputTokens,
	}
}
