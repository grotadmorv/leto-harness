package main

import (
	"cmp"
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

const defaultModel = "mistralai/mistral-small-2603"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	err := run(ctx)
	switch {
	case errors.Is(err, context.Canceled):
		os.Exit(130)
	case err != nil:
		fmt.Fprintln(os.Stderr, "leto:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	model := flag.String("model", cmp.Or(os.Getenv("LETO_MODEL"), defaultModel), "OpenRouter model, as provider/name")
	flag.Parse()

	key := os.Getenv("OPENROUTER_API_KEY")
	prompt := strings.Join(flag.Args(), " ")
	switch {
	case key == "":
		return errors.New("OPENROUTER_API_KEY is not set")
	case prompt == "":
		return errors.New(`no prompt: leto "your question"`)
	}
	return cli.Ask(ctx, openrouter.New(openrouter.DefaultURL, key), *model, prompt, os.Stdout, os.Stderr)
}
