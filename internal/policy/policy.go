package policy

import (
	"fmt"
	"path"
	"strings"
)

type Action string

const ReadFile Action = "fs.read"

type Request struct {
	Action   Action
	Resource string
}

type Effect string

const (
	Deny  Effect = "deny"
	Allow Effect = "allow"
)

type Rule struct {
	ID      string
	Effect  Effect
	Action  Action
	Pattern string
}

type Decision struct {
	Effect Effect
	Rule   string
}

type Engine struct{ rules []Rule }

func New(rules ...Rule) (*Engine, error) {
	seen := map[string]bool{}
	for _, r := range rules {
		if r.ID == "" || seen[r.ID] {
			return nil, fmt.Errorf("policy: rule id %q is empty or duplicated", r.ID)
		}
		seen[r.ID] = true
		if r.Effect != Deny && r.Effect != Allow {
			return nil, fmt.Errorf("policy: rule %s: unknown effect %q", r.ID, r.Effect)
		}
		if r.Action == "" {
			return nil, fmt.Errorf("policy: rule %s: no action", r.ID)
		}
		if _, err := path.Match(r.Pattern, ""); err != nil || r.Pattern == "" || strings.Contains(r.Pattern, "/") {
			return nil, fmt.Errorf("policy: rule %s: invalid pattern %q", r.ID, r.Pattern)
		}
	}
	return &Engine{rules: rules}, nil
}

func (e *Engine) Decide(req Request) Decision {
	for _, effect := range []Effect{Deny, Allow} {
		for _, r := range e.rules {
			if r.Effect == effect && r.matches(req) {
				return Decision{Effect: effect, Rule: r.ID}
			}
		}
	}
	return Decision{Effect: Deny, Rule: "default"}
}

func (r Rule) matches(req Request) bool {
	if r.Action != req.Action {
		return false
	}
	for segment := range strings.SplitSeq(req.Resource, "/") {
		if ok, _ := path.Match(r.Pattern, segment); ok {
			return true
		}
	}
	return false
}
