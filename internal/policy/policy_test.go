package policy

import "testing"

func TestDecide(t *testing.T) {
	e, err := New(
		Rule{ID: "read", Effect: Allow, Action: ReadFile, Pattern: "*"},
		Rule{ID: "env", Effect: Deny, Action: ReadFile, Pattern: ".env*"},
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
		{Request{"fs.write", "main.go"}, Decision{Deny, "default"}},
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
	valid := Rule{ID: "a", Effect: Deny, Action: ReadFile, Pattern: "*"}
	for name, rules := range map[string][]Rule{
		"no id":        {{Effect: Deny, Action: ReadFile, Pattern: "*"}},
		"duplicate id": {valid, valid},
		"bad effect":   {{ID: "a", Effect: "dney", Action: ReadFile, Pattern: "*"}},
		"no action":    {{ID: "a", Effect: Deny, Pattern: "*"}},
		"bad pattern":  {{ID: "a", Effect: Deny, Action: ReadFile, Pattern: "["}},
		"no pattern":   {{ID: "a", Effect: Deny, Action: ReadFile}},
		"path pattern": {{ID: "a", Effect: Deny, Action: ReadFile, Pattern: "a/b"}},
	} {
		if _, err := New(rules...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
