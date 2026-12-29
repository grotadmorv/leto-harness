package policy

import "testing"

func TestDecide(t *testing.T) {
	e, err := New(
		Rule{ID: "read", Effect: Allow, Actions: []Action{ReadFile}, Pattern: "*"},
		Rule{ID: "write", Effect: Ask, Actions: []Action{WriteFile}, Pattern: "*"},
		Rule{ID: "docs", Effect: Allow, Actions: []Action{WriteFile}, Pattern: "docs"},
		Rule{ID: "env", Effect: Deny, Actions: []Action{ReadFile, WriteFile}, Pattern: ".env*"},
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		req  Request
		want Decision
	}{
		{Request{ReadFile, "main.go"}, Decision{Allow, "read"}},
		{Request{ReadFile, "a/b/c.go"}, Decision{Allow, "read"}},
		{Request{ReadFile, ".env.dev"}, Decision{Deny, "env"}},
		{Request{ReadFile, "deploy/.env/key"}, Decision{Deny, "env"}},
		{Request{WriteFile, "main.go"}, Decision{Ask, "write"}},
		{Request{WriteFile, "docs/a.md"}, Decision{Ask, "write"}},
		{Request{WriteFile, ".env"}, Decision{Deny, "env"}},
		{Request{"exec.run", "ls"}, Decision{Deny, "default"}},
	} {
		if got := e.Decide(c.req); got != c.want {
			t.Errorf("%+v: got %+v, want %+v", c.req, got, c.want)
		}
	}
}

func TestEmptyPolicyDenies(t *testing.T) {
	e, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if got := e.Decide(Request{ReadFile, "main.go"}); got.Effect != Deny {
		t.Errorf("got %+v, want deny", got)
	}
}

func TestNewRejectsBrokenRules(t *testing.T) {
	valid := Rule{ID: "a", Effect: Deny, Actions: []Action{ReadFile}, Pattern: "*"}
	for name, rules := range map[string][]Rule{
		"no id":        {{Effect: Deny, Actions: []Action{ReadFile}, Pattern: "*"}},
		"duplicate id": {valid, valid},
		"bad effect":   {{ID: "a", Effect: "dney", Actions: []Action{ReadFile}, Pattern: "*"}},
		"no action":    {{ID: "a", Effect: Deny, Pattern: "*"}},
		"bad pattern":  {{ID: "a", Effect: Deny, Actions: []Action{ReadFile}, Pattern: "["}},
		"no pattern":   {{ID: "a", Effect: Deny, Actions: []Action{ReadFile}}},
		"path pattern": {{ID: "a", Effect: Deny, Actions: []Action{ReadFile}, Pattern: "a/b"}},
	} {
		if _, err := New(rules...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
