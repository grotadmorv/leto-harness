package policy

import (
	"fmt"
	"path"
	"slices"
	"strings"
)

type Action string

const (
	ReadFile  Action = "fs.read"
	WriteFile Action = "fs.write"
	Explore   Action = "exec.read"
	Execute   Action = "exec.run"
	Remember  Action = "memory.write"
	ReadSkill Action = "skill.read"
	Delegate  Action = "agent.explore"
)

type Request struct {
	Action   Action
	Resource string
}

type Effect string

const (
	Deny  Effect = "deny"
	Ask   Effect = "ask"
	Allow Effect = "allow"
)

type Rule struct {
	ID      string
	Effect  Effect
	Actions []Action
	Pattern string
}

type Decision struct {
	Effect Effect
	Rule   string
}

var precedence = []Effect{Deny, Ask, Allow}

type Engine struct{ layers [][]Rule }

func New(rules ...Rule) (*Engine, error) {
	return (&Engine{}).Override(rules...)
}

func (e *Engine) Override(rules ...Rule) (*Engine, error) {
	seen := map[string]bool{}
	for _, layer := range e.layers {
		for _, r := range layer {
			seen[r.ID] = true
		}
	}
	for _, r := range rules {
		if r.ID == "" || seen[r.ID] {
			return nil, fmt.Errorf("policy: rule id %q is empty or duplicated", r.ID)
		}
		seen[r.ID] = true
		if !slices.Contains(precedence, r.Effect) {
			return nil, fmt.Errorf("policy: rule %s: unknown effect %q", r.ID, r.Effect)
		}
		if len(r.Actions) == 0 || slices.Contains(r.Actions, "") {
			return nil, fmt.Errorf("policy: rule %s: no action", r.ID)
		}
		if err := r.checkPattern(); err != nil {
			return nil, err
		}
	}
	return &Engine{layers: append([][]Rule{rules}, e.layers...)}, nil
}

func (e *Engine) Decide(req Request) Decision {
	if id, ok := find(slices.Concat(e.layers...), Deny, req); ok {
		return Decision{Effect: Deny, Rule: id}
	}
	for _, layer := range e.layers {
		for _, effect := range precedence {
			if id, ok := find(layer, effect, req); ok {
				return Decision{Effect: effect, Rule: id}
			}
		}
	}
	return Decision{Effect: Deny, Rule: "default"}
}

func find(rules []Rule, effect Effect, req Request) (string, bool) {
	for _, r := range rules {
		if r.Effect == effect && r.matches(req) {
			return r.ID, true
		}
	}
	return "", false
}

func isExact(a Action) bool { return a != ReadFile && a != WriteFile }

func (r Rule) checkPattern() error {
	invalid := fmt.Errorf("policy: rule %s: invalid pattern %q", r.ID, r.Pattern)
	if r.Pattern == "" {
		return invalid
	}
	if r.Pattern == "*" || !slices.ContainsFunc(r.Actions, func(a Action) bool { return !isExact(a) }) {
		return nil
	}
	if slices.ContainsFunc(r.Actions, isExact) {
		return fmt.Errorf("policy: rule %s: files need their own rules", r.ID)
	}
	if _, err := path.Match(r.Pattern, ""); err != nil || strings.Contains(r.Pattern, "/") {
		return invalid
	}
	return nil
}

func (r Rule) matches(req Request) bool {
	if !slices.Contains(r.Actions, req.Action) {
		return false
	}
	if isExact(req.Action) {
		return r.Pattern == "*" || r.Pattern == req.Resource
	}
	for segment := range strings.SplitSeq(req.Resource, "/") {
		if ok, _ := path.Match(r.Pattern, segment); ok {
			return true
		}
	}
	return false
}
