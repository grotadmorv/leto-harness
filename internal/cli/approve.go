package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/grotadmorv/leto-harness/internal/agent"
)

type Prompter struct {
	in  *bufio.Reader
	out io.Writer
}

var _ agent.Approver = (*Prompter)(nil)

func NewPrompter(in io.Reader, out io.Writer) *Prompter {
	return &Prompter{in: bufio.NewReader(in), out: out}
}

func (p *Prompter) Approve(ctx context.Context, req agent.Approval) (bool, error) {
	fmt.Fprintf(p.out, "\n%s wants %s on %s\n%sAllow? [y/N] ",
		visible(req.Tool), req.Access.Action, visible(req.Access.Resource), visible(req.Preview))

	type answer struct {
		line string
		err  error
	}
	answers := make(chan answer, 1)
	go func() {
		line, err := p.in.ReadString('\n')
		answers <- answer{line, err}
	}()
	select {
	case <-ctx.Done():
		return false, ctx.Err()
	case a := <-answers:
		if a.err != nil {
			return false, a.err
		}
		yes := strings.ToLower(strings.TrimSpace(a.line))
		return yes == "y" || yes == "yes", nil
	}
}

func visible(s string) string {
	var b strings.Builder
	for _, r := range s {
		if unicode.IsPrint(r) || r == '\n' || r == '\t' {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "<U+%04X>", r)
		}
	}
	return b.String()
}
