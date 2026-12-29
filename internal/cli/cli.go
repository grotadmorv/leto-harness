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

type Runner interface {
	Run(ctx context.Context, history []message.Message, emit func(agent.Event)) (agent.Turn, error)
}

func Ask(ctx context.Context, r Runner, history []message.Message, out, info io.Writer) error {
	midLine := false
	endLine := func() {
		if midLine {
			fmt.Fprintln(out)
			midLine = false
		}
	}
	turn, err := r.Run(ctx, history, func(e agent.Event) {
		switch e := e.(type) {
		case agent.TextDelta:
			midLine = true
			io.WriteString(out, printable(e.Text))
		case agent.ToolStarted:
			endLine()
			fmt.Fprintf(info, "-> %s %s\n", printable(e.Call.Name), printable(e.Call.Args))
		case agent.ToolFinished:
			if e.Result.Outcome == message.OK {
				fmt.Fprintf(info, "<- ok, %d bytes\n", len(e.Result.Content))
			} else {
				fmt.Fprintf(info, "<- %s: %s\n", e.Result.Outcome, printable(e.Result.Content))
			}
		}
	})
	endLine()
	if u := turn.Usage; u.Total() > 0 {
		fmt.Fprintf(info, "tokens: %d in (%d cached), %d out, $%.6f\n", u.Input, u.Cached, u.Output, u.Cost)
	}
	if err != nil {
		return err
	}
	if turn.Finish != agent.FinishStop {
		fmt.Fprintf(info, "warning: the answer may be incomplete (%s)\n", turn.Finish)
	}
	return nil
}

func printable(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) && r != '\n' && r != '\t' {
			return -1
		}
		return r
	}, s)
}
