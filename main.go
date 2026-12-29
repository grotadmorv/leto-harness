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
	"slices"
	"strings"
	"time"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/cli"
	"github.com/grotadmorv/leto-harness/internal/config"
	"github.com/grotadmorv/leto-harness/internal/explore"
	"github.com/grotadmorv/leto-harness/internal/memory"
	"github.com/grotadmorv/leto-harness/internal/message"
	"github.com/grotadmorv/leto-harness/internal/openrouter"
	"github.com/grotadmorv/leto-harness/internal/policy"
	"github.com/grotadmorv/leto-harness/internal/prompt"
	"github.com/grotadmorv/leto-harness/internal/sandbox"
	"github.com/grotadmorv/leto-harness/internal/session"
	"github.com/grotadmorv/leto-harness/internal/skill"
	"github.com/grotadmorv/leto-harness/internal/tool"
)

const (
	envFile          = ".env.dev"
	instructionsFile = "AGENTS.md"
	defaultModel     = "mistralai/mistral-small-2603"
)

var commandLimits = sandbox.Limits{Memory: 512 << 20, Processes: 128, Timeout: time.Minute}

const compactAt = 12_000

var (
	limits       = agent.Limits{Steps: 8, OutputTokens: 4096, FreshTokens: 20_000}
	helperLimits = agent.Limits{Steps: 5, OutputTokens: 600, FreshTokens: 8_000}
)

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
	{ID: "remember", Effect: policy.Ask, Actions: []policy.Action{policy.Remember}, Pattern: "*"},
	{ID: "read-skill", Effect: policy.Allow, Actions: []policy.Action{policy.ReadSkill}, Pattern: "*"},
	{ID: "explore-project", Effect: policy.Allow, Actions: []policy.Action{policy.Delegate}, Pattern: "*"},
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
	helperModel := flag.String("helper-model", cmp.Or(os.Getenv("LETO_HELPER_MODEL"), env["LETO_HELPER_MODEL"]), "model of the explore helper, same as -model by default")
	resume := flag.Bool("continue", false, "resume the last conversation of this project")
	flag.Parse()

	key := cmp.Or(os.Getenv("OPENROUTER_API_KEY"), env["OPENROUTER_API_KEY"])
	question := strings.Join(flag.Args(), " ")
	switch {
	case key == "":
		return errors.New("OPENROUTER_API_KEY is not set, in the environment or in " + envFile)
	case question == "" && !cli.IsTerminal(os.Stdin):
		return errors.New(`no question: leto "your question", or leto alone in a terminal`)
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	engine, err := loadPolicy(configDir)
	if err != nil {
		return err
	}
	workspace, err := tool.OpenWorkspace(".")
	if err != nil {
		return err
	}
	data, err := dataDir()
	if err != nil {
		return err
	}
	project, err := projectPath()
	if err != nil {
		return err
	}
	saved, history, err := openSession(data, project, *resume)
	if err != nil {
		return err
	}
	defer saved.Close()
	a := &agent.Agent{
		Session:   saved.ID,
		Model:     openrouter.New(openrouter.DefaultURL, key),
		ModelName: *model,
		Tools:     []agent.Tool{tool.ReadFile{Workspace: workspace}, tool.WriteFile{Workspace: workspace}, tool.EditFile{Workspace: workspace}},
		Policy:    engine,
		Limits:    limits,
	}
	helper := &agent.Agent{
		Session:   rand.Text(),
		Model:     a.Model,
		ModelName: cmp.Or(*helperModel, *model),
		Tools:     []agent.Tool{tool.ReadFile{Workspace: workspace}},
		Policy:    engine,
		Limits:    helperLimits,
	}
	if box, err := openSandbox(engine, data); err != nil {
		fmt.Fprintln(os.Stderr, "leto: bash is disabled:", err)
	} else {
		defer box.Close()
		box.Warm(false)
		a.Tools = append(a.Tools, tool.Bash{Sandbox: box})
		helper.Tools = append(helper.Tools, tool.Bash{Sandbox: box})
	}
	explorer, err := explore.New(helper, cli.WatchHelper(os.Stderr))
	if err != nil {
		return err
	}
	a.Tools = append(a.Tools, explorer)
	skills, err := loadSkills(engine, filepath.Join(configDir, "leto", "skills"))
	if err != nil {
		return err
	}
	if len(skills) > 0 {
		a.Tools = append(a.Tools, tool.Skill{Skills: skills})
	}
	notes := memory.Open(filepath.Join(data, "memory"), project)
	if len(history) == 0 {
		instructions, err := projectInstructions(engine, workspace)
		if err != nil {
			return err
		}
		remembered, err := notes.Text()
		if err != nil {
			return err
		}
		history = prompt.Open(instructions, remembered, skill.Index(skills))
	}
	chat := &cli.Chat{Runner: a, Store: saved, History: history, CompactAt: compactAt, Out: os.Stdout, Info: os.Stderr}
	prompter := cli.NewPrompter(os.Stdin, os.Stderr)
	if cli.IsTerminal(os.Stdin) {
		a.Approver = prompter
		a.Tools = append(a.Tools, tool.Memory{Store: notes})
	}
	if question == "" {
		return prompter.Chat(chat)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return chat.Say(ctx, question)
}

func dataDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	dir := filepath.Join(cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share")), "leto")
	return dir, config.OutOfReach(".", dir)
}

func projectPath() (string, error) {
	dir, err := filepath.Abs(".")
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(dir)
}

func openSession(data, project string, resume bool) (*session.Session, []message.Message, error) {
	dir := filepath.Join(data, "sessions")
	if !resume {
		return session.New(dir, project), nil, nil
	}
	saved, history, err := session.Latest(dir, project)
	if err == nil {
		fmt.Fprintf(os.Stderr, "resumed: %d messages\n", len(history))
	}
	return saved, history, err
}

func loadSkills(engine *policy.Engine, dir string) ([]skill.Skill, error) {
	if err := config.OutOfReach(".", dir); err != nil {
		return nil, err
	}
	skills, problems := skill.Load(dir)
	for _, problem := range problems {
		fmt.Fprintln(os.Stderr, "leto:", problem)
	}
	return slices.DeleteFunc(skills, func(s skill.Skill) bool {
		return engine.Decide(policy.Request{Action: policy.ReadSkill, Resource: s.Name}).Effect == policy.Deny
	}), nil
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

func loadPolicy(dir string) (*policy.Engine, error) {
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

func openSandbox(engine *policy.Engine, data string) (*sandbox.Sandbox, error) {
	return sandbox.Open(sandbox.Config{
		Rootfs:    filepath.Join(data, "rootfs"),
		Workspace: ".",
		Hidden:    func(name string) bool { return isSecret(engine, name) },
		Limits:    commandLimits,
	})
}

func isSecret(engine *policy.Engine, name string) bool {
	return engine.Decide(policy.Request{Action: policy.ReadFile, Resource: name}).Effect == policy.Deny
}
