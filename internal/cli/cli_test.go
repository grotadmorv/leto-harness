package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
)

type fakeRunner struct {
	events []agent.Event
	turn   agent.Turn
	err    error
}

func (f fakeRunner) Run(_ context.Context, _ []message.Message, emit func(agent.Event)) (agent.Turn, error) {
	for _, e := range f.events {
		emit(e)
	}
	return f.turn, f.err
}

func (fakeRunner) Summarize(context.Context, []message.Message) (string, agent.Usage, error) {
	return "", agent.Usage{}, nil
}

func TestAsk(t *testing.T) {
	call := message.ToolCall{ID: "1", Name: "read_file", Args: `{"path":"a"}`}
	var out, info strings.Builder
	r := fakeRunner{
		events: []agent.Event{
			agent.TextDelta{Text: "let me\x1b[2J look"},
			agent.ToolStarted{Call: call},
			agent.ToolFinished{Call: call, Result: message.ToolResult{Outcome: message.OK, Content: "abc"}},
			agent.ToolStarted{Call: call},
			agent.ToolFinished{Call: call, Result: message.ToolResult{Outcome: message.Denied, Content: "no"}},
			agent.TextDelta{Text: "\tdone"},
		},
		turn: agent.Turn{Finish: agent.FinishLength, Usage: agent.Usage{Input: 7, Output: 3, Cached: 2, Cost: 0.0000255}},
	}
	if _, err := Ask(t.Context(), r, nil, &out, &info); err != nil {
		t.Fatal(err)
	}
	if want := "let me[2J look\n\tdone\n"; out.String() != want {
		t.Errorf("out = %q, want %q", out.String(), want)
	}
	want := "-> read_file {\"path\":\"a\"}\n<- ok, 3 bytes\n" +
		"-> read_file {\"path\":\"a\"}\n<- denied: no\n" +
		"tokens: 7 in (2 cached), 3 out, $0.000025\n" +
		"warning: the answer may be incomplete (length)\n"
	if info.String() != want {
		t.Errorf("info = %q\nwant   %q", info.String(), want)
	}
}

func TestAskReturnsError(t *testing.T) {
	want := errors.New("boom")
	var out, info strings.Builder
	if _, err := Ask(t.Context(), fakeRunner{err: want}, nil, &out, &info); !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
	if out.String() != "" || info.String() != "" {
		t.Errorf("out = %q, info = %q, want nothing", out.String(), info.String())
	}
}
