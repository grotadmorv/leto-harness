package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
	"unicode"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

type Prompter struct {
	in  *bufio.Reader
	out io.Writer
}

var _ agent.Approver = (*Prompter)(nil)

func NewPrompter(in io.Reader, out io.Writer) *Prompter {
	return &Prompter{in: bufio.NewReader(in), out: out}
}

func (p *Prompter) Approve(ctx context.Context, req agent.Approval) (agent.Answer, error) {
	fmt.Fprintf(p.out, "\n%s wants %s on %s\n%sAllow? [y] once, [a] %s, [N] no: ",
		visible(req.Tool), req.Access.Action, visible(req.Access.Resource), visible(req.Preview), always(req.Access.Action))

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
		return agent.Refuse, ctx.Err()
	case a := <-answers:
		if a.err != nil {
			return agent.Refuse, a.err
		}
		switch strings.ToLower(strings.TrimSpace(a.line)) {
		case "y", "yes":
			return agent.AllowOnce, nil
		case "a", "always":
			return agent.AllowSession, nil
		}
		return agent.Refuse, nil
	}
}

func always(a policy.Action) string {
	if a == policy.WriteFile {
		return "any change to this file until leto exits"
	}
	return "this exact command until leto exits"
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
