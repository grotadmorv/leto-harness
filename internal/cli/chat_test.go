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
	seen  [][]message.Message
	fails error
	next  func()
}

func (c *chatRunner) Run(_ context.Context, h []message.Message, _ func(agent.Event)) (agent.Turn, error) {
	defer c.next()
	c.seen = append(c.seen, slices.Clone(h))
	if len(c.seen) == 1 && c.fails != nil {
		return agent.Turn{Messages: h}, c.fails
	}
	return agent.Turn{Messages: append(h, message.NewText(message.Assistant, "ok")), Finish: agent.FinishStop}, nil
}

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
		if err := NewPrompter(in, io.Discard).Chat(r, prompt.Open(""), io.Discard); err != nil {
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
	if err := NewPrompter(strings.NewReader(""), io.Discard).Chat(r, nil, io.Discard); err != nil || len(r.seen) != 0 {
		t.Errorf("got %v after %d turns", err, len(r.seen))
	}
}
