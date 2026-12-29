package openrouter

import (
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
)

func toWireRequest(req agent.Request) (wireRequest, error) {
	out := wireRequest{SessionID: req.Session, Model: req.Model, MaxTokens: req.MaxTokens, Stream: true}
	if strings.HasPrefix(req.Model, "anthropic/") {
		out.CacheControl = &wireCacheControl{Type: "ephemeral"}
	}
	for _, m := range req.Messages {
		wire, err := toWireMessages(m)
		if err != nil {
			return wireRequest{}, err
		}
		out.Messages = append(out.Messages, wire...)
	}
	for _, spec := range req.Tools {
		t := wireTool{Type: "function"}
		t.Function.Name = spec.Name
		t.Function.Description = spec.Description
		t.Function.Parameters = spec.Schema
		out.Tools = append(out.Tools, t)
	}
	return out, nil
}

func toWireMessages(m message.Message) ([]wireMessage, error) {
	switch m.Role {
	case message.System, message.User, message.Assistant:
		wire, err := toWireMessage(m)
		return []wireMessage{wire}, err
	case message.Tool:
		return toWireResults(m)
	default:
		return nil, fmt.Errorf("openrouter: unsupported role %q", m.Role)
	}
}

func toWireMessage(m message.Message) (wireMessage, error) {
	out := wireMessage{Role: string(m.Role)}
	for _, p := range m.Parts {
		switch p := p.(type) {
		case message.Text:
		case message.ToolCall:
			out.ToolCalls = append(out.ToolCalls, wireToolCall{
				ID:       p.ID,
				Type:     "function",
				Function: wireFunction{Name: p.Name, Arguments: p.Args},
			})
		default:
			return wireMessage{}, fmt.Errorf("openrouter: unsupported part %T in %s message", p, m.Role)
		}
	}
	if text := m.Text(); text != "" || len(out.ToolCalls) == 0 {
		out.Content = &text
	}
	return out, nil
}

func toWireResults(m message.Message) ([]wireMessage, error) {
	var out []wireMessage
	for _, p := range m.Parts {
		r, ok := p.(message.ToolResult)
		if !ok {
			return nil, fmt.Errorf("openrouter: unsupported part %T in %s message", p, m.Role)
		}
		content := r.Content
		if r.Outcome != message.OK {
			content = string(r.Outcome) + ": " + content
		}
		out = append(out, wireMessage{Role: "tool", ToolCallID: r.CallID, Content: &content})
	}
	return out, nil
}

type toolCalls map[int]*message.ToolCall

func (t toolCalls) add(d wireToolCallDelta) {
	c := t[d.Index]
	if c == nil {
		c = &message.ToolCall{}
		t[d.Index] = c
	}
	if d.ID != "" {
		c.ID = d.ID
	}
	if d.Function.Name != "" {
		c.Name = d.Function.Name
	}
	c.Args += d.Function.Arguments
}

func (t toolCalls) parts() ([]message.Part, error) {
	var parts []message.Part
	for _, i := range slices.Sorted(maps.Keys(t)) {
		if t[i].ID == "" || t[i].Name == "" {
			return nil, fmt.Errorf("openrouter: tool call %d has no id or name", i)
		}
		parts = append(parts, *t[i])
	}
	return parts, nil
}

func toFinish(reason string) agent.Finish {
	switch reason {
	case "stop":
		return agent.FinishStop
	case "length":
		return agent.FinishLength
	case "tool_calls":
		return agent.FinishTools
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
		Cost:       u.Cost,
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
