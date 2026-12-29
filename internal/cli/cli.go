// Package cli is the terminal client: it renders events and nothing else.
package cli

import (
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
)

// Ask sends one prompt and streams the answer to out. Everything that is not
// the answer goes to info, so out can be piped.
func Ask(ctx context.Context, m agent.Model, model, prompt string, out, info io.Writer) error {
	req := agent.Request{
		Model:    model,
		Messages: []message.Message{message.NewText(message.User, prompt)},
	}
	started := false
	done, err := m.Stream(ctx, req, func(e agent.Event) {
		if d, ok := e.(agent.TextDelta); ok {
			started = true
			io.WriteString(out, printable(d.Text))
		}
	})
	if started {
		fmt.Fprintln(out)
	}
	if err != nil {
		return err
	}
	if done.Finish != agent.FinishStop {
		fmt.Fprintf(info, "warning: the answer may be incomplete (%s)\n", done.Finish)
	}
	u := done.Usage
	fmt.Fprintf(info, "tokens: %d in (%d cached), %d out\n", u.Input, u.Cached, u.Output)
	return nil
}

// printable drops control characters. Model output is untrusted: an escape
// sequence could rewrite the screen or reach the clipboard.
func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
