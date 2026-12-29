package openrouter

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
)

func toWireRequest(req agent.Request) (wireRequest, error) {
	out := wireRequest{Model: req.Model, Stream: true}
	for _, m := range req.Messages {
		wm, err := toWireMessage(m)
		if err != nil {
			return wireRequest{}, err
		}
		out.Messages = append(out.Messages, wm)
	}
	return out, nil
}

func toWireMessage(m message.Message) (wireMessage, error) {
	switch m.Role {
	case message.System, message.User, message.Assistant:
	default:
		return wireMessage{}, fmt.Errorf("openrouter: unsupported role %q", m.Role)
	}
	for _, p := range m.Parts {
		if _, ok := p.(message.Text); !ok {
			return wireMessage{}, fmt.Errorf("openrouter: unsupported part %T", p)
		}
	}
	return wireMessage{Role: string(m.Role), Content: m.Text()}, nil
}

func toFinish(reason string) agent.Finish {
	switch reason {
	case "stop":
		return agent.FinishStop
	case "length":
		return agent.FinishLength
	case "content_filter":
		return agent.FinishFiltered
	default:
		return agent.FinishUnknown
	}
}

func toUsage(u wireUsage) agent.Usage {
	return agent.Usage{
		Input:      u.PromptTokens,
		Output:     u.CompletionTokens,
		Cached:     u.PromptTokensDetails.CachedTokens,
		CacheWrite: u.PromptTokensDetails.CacheWriteTokens,
	}
}

func toError(status int, e wireError) *agent.ModelError {
	if status == http.StatusOK {
		status, _ = strconv.Atoi(string(e.Code))
	}
	kind := agent.ErrUnavailable
	switch {
	case status == http.StatusUnauthorized, status == http.StatusForbidden:
		kind = agent.ErrAuth
	case status == http.StatusPaymentRequired:
		kind = agent.ErrCredit
	case status == http.StatusTooManyRequests:
		kind = agent.ErrRateLimited
	case status == http.StatusRequestTimeout:
		kind = agent.ErrUnavailable
	case status >= 400 && status < 500:
		kind = agent.ErrInvalid
	}
	return &agent.ModelError{Kind: kind, Message: e.Message}
}
