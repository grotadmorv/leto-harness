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
	Execute   Action = "exec.run"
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

type Engine struct{ rules []Rule }

func New(rules ...Rule) (*Engine, error) {
	seen := map[string]bool{}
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
		if _, err := path.Match(r.Pattern, ""); err != nil || r.Pattern == "" || strings.Contains(r.Pattern, "/") {
			return nil, fmt.Errorf("policy: rule %s: invalid pattern %q", r.ID, r.Pattern)
		}
	}
	return &Engine{rules: rules}, nil
}

func (e *Engine) Decide(req Request) Decision {
	for _, effect := range precedence {
		for _, r := range e.rules {
			if r.Effect == effect && r.matches(req) {
				return Decision{Effect: effect, Rule: r.ID}
			}
		}
	}
	return Decision{Effect: Deny, Rule: "default"}
}

func (r Rule) matches(req Request) bool {
	if !slices.Contains(r.Actions, req.Action) {
		return false
	}
	for segment := range strings.SplitSeq(req.Resource, "/") {
		if ok, _ := path.Match(r.Pattern, segment); ok {
			return true
		}
	}
	return false
}
