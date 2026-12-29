package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/grotadmorv/leto-harness/internal/policy"
)

type fileRule struct {
	ID      string          `json:"id"`
	Effect  policy.Effect   `json:"effect"`
	Actions []policy.Action `json:"actions"`
	Pattern string          `json:"pattern"`
}

func ProjectRules(configDir, workspace string) ([]policy.Rule, error) {
	project, err := realPath(workspace)
	if err != nil {
		return nil, err
	}
	file := filepath.Join(configDir, "leto", "policy.json")
	if err := OutOfReach(project, configDir, filepath.Dir(file), file); err != nil {
		return nil, err
	}

	raw, err := os.Open(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer raw.Close()
	projects := map[string][]fileRule{}
	dec := json.NewDecoder(raw)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&projects); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var rules []policy.Rule
	for _, r := range projects[project] {
		rules = append(rules, policy.Rule(r))
	}
	return rules, nil
}

func OutOfReach(workspace string, names ...string) error {
	project, err := realPath(workspace)
	if err != nil {
		return err
	}
	for _, name := range names {
		real, err := realPath(name)
		if errors.Is(err, fs.ErrNotExist) {
			real, err = filepath.Abs(name)
		}
		if err != nil {
			return err
		}
		if rel, err := filepath.Rel(project, real); err == nil && filepath.IsLocal(rel) {
			return fmt.Errorf("%s holds the leto files: start leto from a project folder", project)
		}
	}
	return nil
}

func realPath(name string) (string, error) {
	abs, err := filepath.Abs(name)
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(abs)
}

func ReadEnv(name string) (map[string]string, error) {
	raw, err := os.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	env := map[string]string{}
	for line := range strings.Lines(string(raw)) {
		key, value, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(line), "export "), "=")
		if ok && !strings.HasPrefix(key, "#") {
			env[strings.TrimSpace(key)] = unquote(strings.TrimSpace(value))
		}
	}
	return env, nil
}

func unquote(s string) string {
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}
