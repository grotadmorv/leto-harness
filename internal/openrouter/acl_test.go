package openrouter

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
)

func TestToWireRequest(t *testing.T) {
	wire, err := toWireRequest(agent.Request{Model: "a/b", Messages: []message.Message{
		message.NewText(message.System, "be brief"),
		message.NewText(message.User, "hi"),
	}})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(wire)
	want := `{"model":"a/b","messages":[{"role":"system","content":"be brief"},{"role":"user","content":"hi"}],"stream":true}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestToWireRequestRejectsUnknownRole(t *testing.T) {
	_, err := toWireRequest(agent.Request{Messages: []message.Message{message.NewText("oracle", "hi")}})
	if err == nil {
		t.Error("unknown role was accepted")
	}
}

func TestToWireRequestWithTools(t *testing.T) {
	wire, err := toWireRequest(agent.Request{
		Model:     "a/b",
		MaxTokens: 50,
		Tools:     []agent.ToolSpec{{Name: "read_file", Description: "d", Schema: json.RawMessage(`{"type":"object"}`)}},
		Messages: []message.Message{
			{Role: message.Assistant, Parts: []message.Part{
				message.ToolCall{ID: "1", Name: "read_file", Args: `{"path":"a"}`},
				message.ToolCall{ID: "2", Name: "read_file", Args: `{"path":"b"}`},
			}},
			{Role: message.Tool, Parts: []message.Part{
				message.ToolResult{CallID: "1", Outcome: message.OK, Content: "A"},
				message.ToolResult{CallID: "2", Outcome: message.Denied, Content: "secret"},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := json.Marshal(wire)
	want := `{"model":"a/b","messages":[` +
		`{"role":"assistant","content":null,"tool_calls":[` +
		`{"id":"1","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"a\"}"}},` +
		`{"id":"2","type":"function","function":{"name":"read_file","arguments":"{\"path\":\"b\"}"}}]},` +
		`{"role":"tool","content":"A","tool_call_id":"1"},` +
		`{"role":"tool","content":"denied: secret","tool_call_id":"2"}],` +
		`"tools":[{"type":"function","function":{"name":"read_file","description":"d","parameters":{"type":"object"}}}],` +
		`"max_tokens":50,"stream":true}`
	if string(got) != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestToolCallsRejectsMissingID(t *testing.T) {
	calls := toolCalls{}
	calls.add(wireToolCallDelta{Function: wireFunction{Name: "read_file"}})
	if _, err := calls.parts(); err == nil {
		t.Error("a tool call without id was accepted")
	}
}

func TestToFinish(t *testing.T) {
	for in, want := range map[string]agent.Finish{
		"stop": agent.FinishStop, "tool_calls": agent.FinishTools, "length": agent.FinishLength,
		"content_filter": agent.FinishFiltered, "": agent.FinishUnknown, "new": agent.FinishUnknown,
	} {
		if got := toFinish(in); got != want {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

func TestToError(t *testing.T) {
	for _, c := range []struct {
		status int
		code   string
		want   agent.ErrorKind
	}{
		{401, `401`, agent.ErrAuth},
		{402, `402`, agent.ErrCredit},
		{429, `429`, agent.ErrRateLimited},
		{404, `404`, agent.ErrInvalid},
		{502, `502`, agent.ErrUnavailable},
		{200, `429`, agent.ErrRateLimited},
		{200, `"server_error"`, agent.ErrUnavailable},
		{200, ``, agent.ErrUnavailable},
	} {
		if got := toError(c.status, wireError{Code: json.RawMessage(c.code)}).Kind; got != c.want {
			t.Errorf("%d %s: got %q, want %q", c.status, c.code, got, c.want)
		}
	}
}

func TestCacheHints(t *testing.T) {
	for model, want := range map[string]string{
		"mistralai/x": `{"session_id":"s","model":"mistralai/x","messages":null,"stream":true}`,
		"anthropic/x": `{"session_id":"s","cache_control":{"type":"ephemeral"},"model":"anthropic/x","messages":null,"stream":true}`,
	} {
		wire, err := toWireRequest(agent.Request{Session: "s", Model: model})
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := json.Marshal(wire); string(got) != want {
			t.Errorf("got  %s\nwant %s", got, want)
		}
	}
}

func TestNextRequestExtendsThePreviousOne(t *testing.T) {
	history := []message.Message{
		message.NewText(message.System, "be brief"),
		message.NewText(message.User, "hi"),
		{Role: message.Assistant, Parts: []message.Part{message.ToolCall{ID: "1", Name: "read_file", Args: `{"path":"a"}`}}},
		{Role: message.Tool, Parts: []message.Part{message.ToolResult{CallID: "1", Outcome: message.Failed, Content: "file not found"}}},
		message.NewText(message.Assistant, "missing"),
	}
	previous := ""
	for n := 1; n <= len(history); n++ {
		wire, err := toWireRequest(agent.Request{Messages: history[:n]})
		if err != nil {
			t.Fatal(err)
		}
		raw, _ := json.Marshal(wire.Messages)
		body := strings.TrimSuffix(string(raw), "]")
		if !strings.HasPrefix(body, previous) {
			t.Errorf("request %d rewrites the past:\n%s\n%s", n, previous, body)
		}
		previous = body
	}
}
