package cli

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/agent"
)

type fakeModel struct {
	deltas []string
	done   agent.Completion
	err    error
}

func (f fakeModel) Stream(_ context.Context, _ agent.Request, emit func(agent.Event)) (agent.Completion, error) {
	for _, d := range f.deltas {
		emit(agent.TextDelta{Text: d})
	}
	return f.done, f.err
}

func TestAsk(t *testing.T) {
	var out, info strings.Builder
	m := fakeModel{
		deltas: []string{"a\x1b[2J", "\tb\nc"},
		done:   agent.Completion{Finish: agent.FinishLength, Usage: agent.Usage{Input: 7, Output: 3, Cached: 2}},
	}
	if err := Ask(t.Context(), m, "a/b", "hi", &out, &info); err != nil {
		t.Fatal(err)
	}
	if want := "a[2J\tb\nc\n"; out.String() != want {
		t.Errorf("out = %q, want %q", out.String(), want)
	}
	if want := "warning: the answer may be incomplete (length)\ntokens: 7 in (2 cached), 3 out\n"; info.String() != want {
		t.Errorf("info = %q, want %q", info.String(), want)
	}
}

func TestAskReturnsModelError(t *testing.T) {
	want := errors.New("boom")
	var out, info strings.Builder
	if err := Ask(t.Context(), fakeModel{err: want}, "a/b", "hi", &out, &info); !errors.Is(err, want) {
		t.Errorf("got %v, want %v", err, want)
	}
	if out.String() != "" {
		t.Errorf("out = %q, want nothing", out.String())
	}
}
