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

	"github.com/grotadmorv/leto-harness/internal/message"
	"github.com/grotadmorv/leto-harness/internal/prompt"
)

const pasteDelay = 30 * time.Millisecond

func (p *Prompter) Chat(r Runner, history []message.Message, out io.Writer) error {
	fmt.Fprintln(p.out, "Ctrl+C stops an answer, Ctrl+D quits.")
	for {
		next, err := p.exchange(r, history, out)
		if errors.Is(err, io.EOF) {
			fmt.Fprintln(p.out)
			return nil
		}
		if err != nil {
			return err
		}
		history = next
	}
}

func (p *Prompter) exchange(r Runner, history []message.Message, out io.Writer) ([]message.Message, error) {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	fmt.Fprint(p.out, "\n> ")
	question, err := p.readQuestion(ctx)
	if errors.Is(err, context.Canceled) {
		return nil, io.EOF
	}
	if err != nil {
		return nil, err
	}
	if question == "" {
		return history, nil
	}
	turn, err := Ask(ctx, r, prompt.Ask(history, question), out, p.out)
	switch {
	case errors.Is(err, context.Canceled):
		fmt.Fprintln(p.out, "interrupted")
		return prompt.Close(turn.Messages, "interrupted by the user"), nil
	case err != nil:
		fmt.Fprintln(p.out, "leto:", err)
		return prompt.Close(turn.Messages, "error"), nil
	}
	return prompt.Close(turn.Messages, "no answer"), nil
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
