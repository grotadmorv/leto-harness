package cli

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
	"github.com/grotadmorv/leto-harness/internal/prompt"
)

type chatRunner struct {
	seen               [][]message.Message
	fails              error
	next               func()
	context, summaries int
}

func (c *chatRunner) Run(_ context.Context, h []message.Message, _ func(agent.Event)) (agent.Turn, error) {
	defer c.next()
	c.seen = append(c.seen, slices.Clone(h))
	if len(c.seen) == 1 && c.fails != nil {
		return agent.Turn{Messages: h}, c.fails
	}
	return agent.Turn{Messages: append(h, message.NewText(message.Assistant, "ok")), Finish: agent.FinishStop, Usage: agent.Usage{Input: 1}, Context: c.context}, nil
}

func (c *chatRunner) Summarize(_ context.Context, h []message.Message) (string, agent.Usage, error) {
	c.summaries++
	return "short", agent.Usage{}, c.fails
}

type memoryStore struct{ turns, compactions int }

func (m *memoryStore) Append([]message.Message) error  { m.turns++; return nil }
func (m *memoryStore) Compact([]message.Message) error { m.compactions++; return nil }

func TestChatKeepsHistory(t *testing.T) {
	for reply, fails := range map[string]error{"ok": nil, "[stopped: error]": errors.New("boom"), "[stopped: interrupted by the user]": context.Canceled} {
		in, w := io.Pipe()
		questions := []string{"second\n", ""}
		r := &chatRunner{fails: fails, next: func() {
			q := questions[0]
			questions = questions[1:]
			go func() {
				time.Sleep(3 * pasteDelay)
				if q == "" {
					w.Close()
					return
				}
				io.WriteString(w, q)
			}()
		}}
		go io.WriteString(w, "first\npasted\n")
		if err := NewPrompter(in, io.Discard).Chat(&Chat{Runner: r, Store: &memoryStore{}, History: prompt.Open("", "", ""), CompactAt: 100, Out: io.Discard, Info: io.Discard}); err != nil {
			t.Fatal(err)
		}
		if len(r.seen) != 2 {
			t.Fatalf("%d turns, want 2", len(r.seen))
		}
		var got []string
		for _, m := range r.seen[1][1:] {
			got = append(got, m.Text())
		}
		if want := []string{"first\npasted", reply, "second"}; !slices.Equal(got, want) {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}

func TestChatQuitsAtEndOfInput(t *testing.T) {
	r := &chatRunner{next: func() {}}
	if err := NewPrompter(strings.NewReader(""), io.Discard).Chat(&Chat{Runner: r}); err != nil || len(r.seen) != 0 {
		t.Errorf("got %v after %d turns", err, len(r.seen))
	}
}

func TestLongChatIsCompacted(t *testing.T) {
	r, store := &chatRunner{next: func() {}, context: 99}, &memoryStore{}
	c := &Chat{Runner: r, Store: store, History: prompt.Open("", "", ""), CompactAt: 100, Out: io.Discard, Info: io.Discard}
	say := func(tokens int) error { r.context = tokens; return c.Say(t.Context(), "q") }
	if err := say(99); err != nil || r.summaries != 0 {
		t.Fatalf("compacted too early: %v", err)
	}
	if err := say(100); err != nil || store.compactions != 1 || len(c.History) != 3 || !strings.Contains(c.History[1].Text(), "short") {
		t.Fatalf("got %v, %d compactions, %+v", err, store.compactions, c.History)
	}
	r.fails = errors.New("down")
	before := len(c.History)
	if err := say(100); err == nil || len(c.History) != before+2 || store.compactions != 1 {
		t.Errorf("failed summary lost history: %v, %d messages", err, len(c.History))
	}
	if err := say(120); err != nil || r.summaries != 2 {
		t.Errorf("retried too soon: %v", err)
	}
	r.fails = nil
	if err := say(150); err != nil || store.compactions != 2 || store.turns != 5 {
		t.Errorf("not retried: %v, %+v", err, store)
	}
}

func TestLimitStillGivesAnAnswer(t *testing.T) {
	r := &limitedRunner{}
	var out strings.Builder
	c := &Chat{Runner: r, Store: &memoryStore{}, History: prompt.Open("", "", ""), CompactAt: 1000, Out: &out, Info: io.Discard}
	if err := c.Say(t.Context(), "q"); err != nil {
		t.Fatal(err)
	}
	if out.String() != "found half\n" || c.History[len(c.History)-1].Text() != "found half" {
		t.Errorf("out = %q, history = %+v", out.String(), c.History)
	}
}

type limitedRunner struct{}

func (*limitedRunner) Run(_ context.Context, h []message.Message, _ func(agent.Event)) (agent.Turn, error) {
	return agent.Turn{Messages: h, Usage: agent.Usage{Input: 1}}, agent.ErrMaxSteps
}

func (*limitedRunner) Summarize(context.Context, []message.Message) (string, agent.Usage, error) {
	return "found half", agent.Usage{Input: 1}, nil
}
