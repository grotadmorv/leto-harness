package cli

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
	"unicode"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

type Prompter struct {
	in    io.Reader
	out   io.Writer
	lines chan string
	start sync.Once
}

var _ agent.Approver = (*Prompter)(nil)

func NewPrompter(in io.Reader, out io.Writer) *Prompter {
	return &Prompter{in: in, out: out, lines: make(chan string)}
}

func (p *Prompter) readLine(ctx context.Context) (string, error) {
	p.start.Do(func() {
		go func() {
			defer close(p.lines)
			in := bufio.NewReader(p.in)
			for {
				line, err := in.ReadString('\n')
				if err != nil {
					return
				}
				p.lines <- line
			}
		}()
	})
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case line, ok := <-p.lines:
		if !ok {
			return "", io.EOF
		}
		return line, nil
	}
}

func (p *Prompter) dropTypedAhead() {
	file, ok := p.in.(*os.File)
	if !ok || !IsTerminal(file) {
		return
	}
	flushInput(file)
	select {
	case <-p.lines:
	default:
	}
}

func (p *Prompter) Approve(ctx context.Context, req agent.Approval) (agent.Answer, error) {
	p.dropTypedAhead()
	fmt.Fprintf(p.out, "\n%s wants %s on %s\n%sAllow? [y] once, [a] %s, [N] no: ",
		visible(req.Tool), req.Access.Action, visible(req.Access.Resource), visible(req.Preview), always(req.Access.Action))

	line, err := p.readLine(ctx)
	if err != nil {
		return agent.Refuse, err
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return agent.AllowOnce, nil
	case "a", "always":
		return agent.AllowSession, nil
	}
	return agent.Refuse, nil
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
