// Command leto is an agent harness. This file only wires the packages together.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"

	"github.com/grotadmorv/leto-harness/internal/cli"
	"github.com/grotadmorv/leto-harness/internal/openrouter"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	err := run(ctx)
	switch {
	case errors.Is(err, context.Canceled):
		os.Exit(130) // the shell convention for Ctrl+C
	case err != nil:
		fmt.Fprintln(os.Stderr, "leto:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	model := flag.String("model", os.Getenv("LETO_MODEL"), "OpenRouter model, as provider/name (default $LETO_MODEL)")
	flag.Parse()

	key := os.Getenv("OPENROUTER_API_KEY")
	prompt := strings.Join(flag.Args(), " ")
	switch {
	case key == "":
		return errors.New("OPENROUTER_API_KEY is not set")
	case *model == "":
		return errors.New("no model: use -model or set LETO_MODEL")
	case prompt == "":
		return errors.New(`no prompt: leto -model provider/name "your question"`)
	}
	return cli.Ask(ctx, openrouter.New(openrouter.DefaultURL, key), *model, prompt, os.Stdout, os.Stderr)
}
