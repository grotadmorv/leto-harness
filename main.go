package main

import (
	"cmp"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/cli"
	"github.com/grotadmorv/leto-harness/internal/config"
	"github.com/grotadmorv/leto-harness/internal/openrouter"
	"github.com/grotadmorv/leto-harness/internal/policy"
	"github.com/grotadmorv/leto-harness/internal/prompt"
	"github.com/grotadmorv/leto-harness/internal/sandbox"
	"github.com/grotadmorv/leto-harness/internal/tool"
)

const (
	envFile          = ".env.dev"
	instructionsFile = "AGENTS.md"
	defaultModel     = "mistralai/mistral-small-2603"
)

var commandLimits = sandbox.Limits{Memory: 512 << 20, Processes: 128, Timeout: time.Minute}

var limits = agent.Limits{Steps: 8, OutputTokens: 4096, FreshTokens: 20_000}

var (
	read  = []policy.Action{policy.ReadFile}
	write = []policy.Action{policy.WriteFile}
	files = []policy.Action{policy.ReadFile, policy.WriteFile}
)

var rules = []policy.Rule{
	{ID: "read-workspace", Effect: policy.Allow, Actions: read, Pattern: "*"},
	{ID: "write-workspace", Effect: policy.Ask, Actions: write, Pattern: "*"},
	{ID: "explore", Effect: policy.Allow, Actions: []policy.Action{policy.Explore}, Pattern: "*"},
	{ID: "run-command", Effect: policy.Ask, Actions: []policy.Action{policy.Execute}, Pattern: "*"},
	{ID: "no-env", Effect: policy.Deny, Actions: files, Pattern: ".env*"},
	{ID: "no-git", Effect: policy.Deny, Actions: files, Pattern: ".git"},
	{ID: "no-ssh", Effect: policy.Deny, Actions: files, Pattern: ".ssh"},
	{ID: "no-pem", Effect: policy.Deny, Actions: files, Pattern: "*.pem"},
	{ID: "no-key", Effect: policy.Deny, Actions: files, Pattern: "*.key"},
}

func main() {
	err := run()
	switch {
	case errors.Is(err, context.Canceled):
		os.Exit(130)
	case err != nil:
		fmt.Fprintln(os.Stderr, "leto:", err)
		os.Exit(1)
	}
}

func run() error {
	env, err := config.ReadEnv(envFile)
	if err != nil {
		return err
	}
	model := flag.String("model", cmp.Or(os.Getenv("LETO_MODEL"), env["LETO_MODEL"], defaultModel), "OpenRouter model, as provider/name")
	flag.Parse()

	key := cmp.Or(os.Getenv("OPENROUTER_API_KEY"), env["OPENROUTER_API_KEY"])
	question := strings.Join(flag.Args(), " ")
	switch {
	case key == "":
		return errors.New("OPENROUTER_API_KEY is not set, in the environment or in " + envFile)
	case question == "" && !cli.IsTerminal(os.Stdin):
		return errors.New(`no question: leto "your question", or leto alone in a terminal`)
	}
	engine, err := loadPolicy()
	if err != nil {
		return err
	}
	workspace, err := tool.OpenWorkspace(".")
	if err != nil {
		return err
	}
	a := &agent.Agent{
		Session:   rand.Text(),
		Model:     openrouter.New(openrouter.DefaultURL, key),
		ModelName: *model,
		Tools:     []agent.Tool{tool.ReadFile{Workspace: workspace}, tool.WriteFile{Workspace: workspace}, tool.EditFile{Workspace: workspace}},
		Policy:    engine,
		Limits:    limits,
	}
	if box, err := openSandbox(engine); err != nil {
		fmt.Fprintln(os.Stderr, "leto: bash is disabled:", err)
	} else {
		defer box.Close()
		box.Warm(false)
		a.Tools = append(a.Tools, tool.Bash{Sandbox: box})
	}
	instructions, err := projectInstructions(engine, workspace)
	if err != nil {
		return err
	}
	history := prompt.Open(instructions)
	prompter := cli.NewPrompter(os.Stdin, os.Stderr)
	if cli.IsTerminal(os.Stdin) {
		a.Approver = prompter
	}
	if question == "" {
		return prompter.Chat(a, history, os.Stdout)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	_, err = cli.Ask(ctx, a, prompt.Ask(history, question), os.Stdout, os.Stderr)
	return err
}

func projectInstructions(engine *policy.Engine, workspace *tool.Workspace) (string, error) {
	if _, err := os.Stat(instructionsFile); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	op, err := tool.ReadFile{Workspace: workspace}.Plan(`{"path":"` + instructionsFile + `"}`)
	if err != nil {
		return "", fmt.Errorf("%s: %w", instructionsFile, err)
	}
	if engine.Decide(op.Access).Effect != policy.Allow {
		return "", fmt.Errorf("%s points to a protected file", instructionsFile)
	}
	return op.Run(context.Background())
}

func loadPolicy() (*policy.Engine, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return nil, err
	}
	project, err := config.ProjectRules(dir, ".")
	if err != nil {
		return nil, err
	}
	engine, err := policy.New(rules...)
	if err != nil {
		return nil, err
	}
	return engine.Override(project...)
}

func openSandbox(engine *policy.Engine) (*sandbox.Sandbox, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	data := cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share"))
	return sandbox.Open(sandbox.Config{
		Rootfs:    filepath.Join(data, "leto", "rootfs"),
		Workspace: ".",
		Hidden:    func(name string) bool { return isSecret(engine, name) },
		Limits:    commandLimits,
	})
}

func isSecret(engine *policy.Engine, name string) bool {
	return engine.Decide(policy.Request{Action: policy.ReadFile, Resource: name}).Effect == policy.Deny
}
