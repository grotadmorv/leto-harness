package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/message"
	"github.com/grotadmorv/leto-harness/internal/prompt"
)

const pasteDelay = 30 * time.Millisecond

type Store interface {
	Append(history []message.Message) error
	Compact(history []message.Message) error
}

type Chat struct {
	Runner    Runner
	Store     Store
	History   []message.Message
	CompactAt int
	Out, Info io.Writer
	postponed int
}

func (c *Chat) Say(ctx context.Context, question string) error {
	turn, err := Ask(ctx, c.Runner, prompt.Ask(c.History, question), c.Out, c.Info)
	if agent.IsLimit(err) {
		turn, err = c.conclude(ctx, turn)
	}
	reason := "no answer"
	switch {
	case errors.Is(err, context.Canceled):
		reason = "interrupted by the user"
	case err != nil:
		reason = "error"
	}
	c.History = prompt.Close(turn.Messages, reason)
	if turn.Usage.Total() > 0 {
		if saveErr := c.Store.Append(c.History); saveErr != nil {
			return errors.Join(err, fmt.Errorf("conversation not saved: %w", saveErr))
		}
	}
	if err != nil || turn.Context < c.CompactAt+c.postponed {
		return err
	}
	if err := c.Compact(ctx); err != nil {
		c.postponed = turn.Context - c.CompactAt/2
		return err
	}
	return nil
}

func (c *Chat) conclude(ctx context.Context, turn agent.Turn) (agent.Turn, error) {
	fmt.Fprintln(c.Info, "limit reached, asking for a conclusion...")
	request := prompt.AskConclusion(turn.Messages)
	answer, usage, err := c.Runner.Summarize(ctx, request)
	printUsage(c.Info, usage)
	turn.Usage = turn.Usage.Add(usage)
	if err != nil {
		return turn, err
	}
	fmt.Fprintln(c.Out, printable(answer))
	turn.Messages = append(request, message.NewText(message.Assistant, answer))
	return turn, nil
}

func (c *Chat) Compact(ctx context.Context) error {
	if len(c.History) < 3 {
		return nil
	}
	fmt.Fprintln(c.Info, "summarizing the conversation...")
	summary, usage, err := c.Runner.Summarize(ctx, prompt.AskSummary(c.History))
	printUsage(c.Info, usage)
	if err != nil {
		return fmt.Errorf("history kept in full: %w", err)
	}
	next := prompt.Restart(c.History, summary)
	if err := c.Store.Compact(next); err != nil {
		return fmt.Errorf("summary not saved, history kept in full: %w", err)
	}
	c.History, c.postponed = next, 0
	return nil
}

func (p *Prompter) Chat(c *Chat) error {
	fmt.Fprintln(p.out, "Ctrl+C stops an answer, Ctrl+D quits, /compact summarizes the conversation.")
	for {
		err := p.exchange(c)
		switch {
		case errors.Is(err, errQuit):
			fmt.Fprintln(p.out)
			return nil
		case errors.Is(err, context.Canceled):
			fmt.Fprintln(p.out, "interrupted")
		case err != nil:
			fmt.Fprintln(p.out, "leto:", err)
		}
	}
}

var errQuit = errors.New("quit")

func (p *Prompter) exchange(c *Chat) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Fprint(p.out, "\n> ")
	question, err := p.readQuestion(ctx)
	switch {
	case err != nil:
		return errQuit
	case question == "":
		return nil
	case question == "/compact":
		return c.Compact(ctx)
	}
	return c.Say(ctx, question)
}

func (p *Prompter) readQuestion(ctx context.Context) (string, error) {
	text, err := p.readLine(ctx)
	if err != nil {
		return "", err
	}
	for {
		paste, cancel := context.WithTimeout(ctx, pasteDelay)
		line, err := p.readLine(paste)
		cancel()
		if err != nil {
			return strings.TrimSpace(text), nil
		}
		text += line
	}
}
