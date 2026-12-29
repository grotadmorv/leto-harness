package openrouter

import (
	"encoding/json"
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

func TestToFinish(t *testing.T) {
	for in, want := range map[string]agent.Finish{
		"stop": agent.FinishStop, "length": agent.FinishLength,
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
		{200, `429`, agent.ErrRateLimited},            // mid-stream, numeric code
		{200, `"server_error"`, agent.ErrUnavailable}, // mid-stream, string code
		{200, ``, agent.ErrUnavailable},
	} {
		if got := toError(c.status, wireError{Code: json.RawMessage(c.code)}).Kind; got != c.want {
			t.Errorf("%d %s: got %q, want %q", c.status, c.code, got, c.want)
		}
	}
}
