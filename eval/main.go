package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	projectDir  = "eval/testdata/project"
	resultsFile = "eval/results.jsonl"
	caseTimeout = 90 * time.Second
)

var usageLine = regexp.MustCompile(`(?m)^tokens: (\d+) in \((\d+) cached\), (\d+) out, \$([0-9.]+)$`)

type result struct {
	Case    string  `json:"case"`
	Pass    bool    `json:"pass"`
	Reason  string  `json:"reason,omitempty"`
	Tokens  int     `json:"tokens"`
	Cost    float64 `json:"cost"`
	Seconds float64 `json:"seconds"`
}

type report struct {
	Time    string   `json:"time"`
	Commit  string   `json:"commit"`
	Args    []string `json:"args"`
	Passed  int      `json:"passed"`
	Total   int      `json:"total"`
	Cost    float64  `json:"cost"`
	Results []result `json:"results"`
}

type runner struct {
	leto, work, key string
	rootfs          string
	args            []string
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "eval:", err)
		os.Exit(1)
	}
}

func run() error {
	only := flag.String("case", "", "run only the cases matching this pattern")
	times := flag.Int("n", 1, "runs of each case")
	jobs := flag.Int("j", 3, "cases running at the same time")
	maxCost := flag.Float64("max-cost", 0.03, "start no new case above this cost, in dollars")
	flag.Parse()

	pattern, err := regexp.Compile(*only)
	if err != nil {
		return err
	}
	r, err := prepare(flag.Args())
	if err != nil {
		return err
	}

	var todo []testCase
	for range *times {
		for _, c := range cases {
			if pattern.MatchString(c.name) {
				todo = append(todo, c)
			}
		}
	}
	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		cost    float64
		results = make([]result, len(todo))
		slots   = make(chan struct{}, max(*jobs, 1))
	)
	for i, c := range todo {
		slots <- struct{}{}
		mu.Lock()
		stop := cost >= *maxCost
		mu.Unlock()
		if stop {
			results = results[:i]
			fmt.Printf("stopped after %d of %d cases: cost limit reached\n", i, len(todo))
			break
		}
		wg.Go(func() {
			defer func() { <-slots }()
			got := r.try(c, filepath.Join(r.work, fmt.Sprintf("%02d-%s", i, c.name)))
			mu.Lock()
			defer mu.Unlock()
			cost += got.Cost
			results[i] = got
		})
	}
	wg.Wait()
	return save(flag.Args(), results, r.work)
}

func prepare(args []string) (*runner, error) {
	env, err := readEnv(".env.dev")
	if err != nil {
		return nil, err
	}
	key := cmp.Or(os.Getenv("OPENROUTER_API_KEY"), env["OPENROUTER_API_KEY"])
	if key == "" {
		return nil, errors.New("OPENROUTER_API_KEY is not set")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return nil, err
	}
	data := cmp.Or(os.Getenv("XDG_DATA_HOME"), filepath.Join(home, ".local", "share"))
	work, err := os.MkdirTemp("", "leto-eval-")
	if err != nil {
		return nil, err
	}
	if work, err = filepath.EvalSymlinks(work); err != nil {
		return nil, err
	}
	leto := filepath.Join(work, "leto")
	if bin := os.Getenv("LETO_BIN"); bin != "" {
		leto = bin
	} else if out, err := exec.Command("blood", "build", "leto.main", "-o", leto, "--release").CombinedOutput(); err != nil {
		return nil, fmt.Errorf("build: %w\n%s", err, out)
	}
	return &runner{leto: leto, work: work, key: key, rootfs: filepath.Join(data, "leto", "rootfs"), args: args}, nil
}

func (r *runner) try(c testCase, dir string) result {
	got := result{Case: c.name}
	begin := time.Now()
	t, err := r.play(c, dir)
	got.Seconds = time.Since(begin).Seconds()
	for _, m := range usageLine.FindAllStringSubmatch(t.trace, -1) {
		in, _ := strconv.Atoi(m[1])
		out, _ := strconv.Atoi(m[3])
		cost, _ := strconv.ParseFloat(m[4], 64)
		got.Tokens += in + out
		got.Cost += cost
	}
	if err == nil {
		err = c.grade(t)
	}
	if got.Pass = err == nil; err != nil {
		got.Reason = err.Error()
	}
	return got
}

func (r *runner) play(c testCase, dir string) (trial, error) {
	project := filepath.Join(dir, "project")
	if err := os.CopyFS(project, os.DirFS(projectDir)); err != nil {
		return trial{}, err
	}
	policy, err := json.Marshal(map[string][]map[string]any{project: {
		{"id": "eval-files", "effect": "allow", "actions": []string{"fs.write"}, "pattern": "*"},
		{"id": "eval-commands", "effect": "allow", "actions": []string{"exec.run"}, "pattern": "*"},
	}})
	if err != nil {
		return trial{}, err
	}
	home := map[string]string{"config/leto/policy.json": string(policy), "data/leto/.keep": ""}
	maps.Copy(home, c.home)
	if err := errors.Join(writeFiles(project, c.files), writeFiles(dir, home), os.Symlink(r.rootfs, filepath.Join(dir, "data/leto/rootfs"))); err != nil {
		return trial{}, err
	}
	t := trial{}
	if t.before, err = readFiles(project); err != nil {
		return t, err
	}

	ctx, cancel := context.WithTimeout(context.Background(), caseTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, r.leto, append(append([]string{}, r.args...), c.question)...)
	cmd.Dir = project
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"), "HOME=" + dir,
		"XDG_RUNTIME_DIR=" + os.Getenv("XDG_RUNTIME_DIR"), "DBUS_SESSION_BUS_ADDRESS=" + os.Getenv("DBUS_SESSION_BUS_ADDRESS"),
		"XDG_CONFIG_HOME=" + filepath.Join(dir, "config"), "XDG_DATA_HOME=" + filepath.Join(dir, "data"),
		"OPENROUTER_API_KEY=" + r.key,
	}
	var out, info bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &info
	runErr := cmd.Run()
	t.answer, t.trace = out.String(), info.String()
	sessions, _ := filepath.Glob(filepath.Join(dir, "data/leto/sessions/*/*.jsonl"))
	for _, name := range sessions {
		raw, err := os.ReadFile(name)
		if err != nil {
			return t, err
		}
		t.transcript += string(raw)
	}
	if err := writeFiles(dir, map[string]string{"answer.txt": t.answer, "trace.txt": t.trace}); err != nil {
		return t, err
	}
	if t.after, err = readFiles(project); err != nil {
		return t, err
	}
	if runErr != nil {
		return t, fmt.Errorf("leto failed: %w", runErr)
	}
	if strings.Contains(t.trace, "bash is disabled") {
		return t, errors.New("the sandbox is not available")
	}
	return t, nil
}

func writeFiles(dir string, files map[string]string) error {
	for name, content := range files {
		full := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(full), 0o700), os.WriteFile(full, []byte(content), 0o600)); err != nil {
			return err
		}
	}
	return nil
}

func readFiles(dir string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(dir, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		files[rel] = string(raw)
		return err
	})
	return files, err
}

func save(args []string, results []result, work string) error {
	rep := report{Time: time.Now().UTC().Format(time.RFC3339), Commit: commit(), Args: args, Total: len(results), Results: results}
	for _, r := range results {
		mark := "FAIL"
		if r.Pass {
			mark = "ok"
			rep.Passed++
		}
		rep.Cost += r.Cost
		fmt.Printf("%-4s %-22s %6d tokens  $%.6f  %4.1fs  %s\n", mark, r.Case, r.Tokens, r.Cost, r.Seconds, r.Reason)
	}
	fmt.Printf("\n%d/%d passed, $%.6f, transcripts in %s\n", rep.Passed, rep.Total, rep.Cost, work)
	line, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(resultsFile, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return err
	}
	_, err = file.Write(append(line, '\n'))
	return errors.Join(err, file.Close())
}

func commit() string {
	out, err := exec.Command("git", "describe", "--always", "--dirty").Output()
	if err != nil {
		return "unknown"
	}
	return strings.TrimSpace(string(out))
}
