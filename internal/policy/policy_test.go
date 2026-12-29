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

func TestOverride(t *testing.T) {
	base, err := New(
		Rule{ID: "ask", Effect: Ask, Actions: []Action{WriteFile, Execute}, Pattern: "*"},
		Rule{ID: "env", Effect: Deny, Actions: []Action{WriteFile}, Pattern: ".env*"},
	)
	if err != nil {
		t.Fatal(err)
	}
	e, err := base.Override(
		Rule{ID: "docs", Effect: Allow, Actions: []Action{WriteFile}, Pattern: "docs"},
		Rule{ID: "list", Effect: Allow, Actions: []Action{Execute}, Pattern: "ls /tmp"},
	)
	if err != nil {
		t.Fatal(err)
	}
	for req, want := range map[Request]Decision{
		{WriteFile, "docs/a.md"}:     {Allow, "docs"},
		{WriteFile, "main.go"}:       {Ask, "ask"},
		{WriteFile, "docs/.env"}:     {Deny, "env"},
		{Execute, "ls /tmp"}:         {Allow, "list"},
		{Execute, "ls /tmp; rm x"}:   {Ask, "ask"},
		{Execute, "rm docs/x"}:       {Ask, "ask"},
		{Remember, "user: add docs"}: {Deny, "default"},
	} {
		if got := e.Decide(req); got != want {
			t.Errorf("%v: got %v, want %v", req, got, want)
		}
	}
	for _, r := range []Rule{
		{ID: "ask", Effect: Allow, Actions: []Action{ReadFile}, Pattern: "*"},
		{ID: "mixed", Effect: Allow, Actions: []Action{ReadFile, Execute}, Pattern: "docs"},
	} {
		if _, err := base.Override(r); err == nil {
			t.Errorf("%+v: accepted", r)
		}
	}
}
