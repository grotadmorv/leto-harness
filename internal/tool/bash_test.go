package tool

import (
	"testing"

	"github.com/grotadmorv/leto-harness/internal/policy"
	"github.com/grotadmorv/leto-harness/internal/sandbox"
)

func TestBashPlan(t *testing.T) {
	op, err := Bash{}.Plan(`{"command":"ls /tmp\nrm x"}`)
	if want := (policy.Request{Action: policy.Execute, Resource: "ls /tmp\nrm x"}); err != nil || op.Access != want {
		t.Errorf("got %+v, %v", op.Access, err)
	}
	for _, args := range []string{`{}`, `{"command":" "}`, `{"command":"a\u0000b"}`, `{"command":"ls","sudo":true}`} {
		if _, err := (Bash{}).Plan(args); err == nil {
			t.Errorf("%s: accepted", args)
		}
	}
}

func TestBashReport(t *testing.T) {
	for want, r := range map[string]sandbox.Result{
		"hi\n":                   {Output: "hi\n"},
		"[no output]":            {},
		"bad\n[exit 2]":          {Output: "bad", ExitCode: 2},
		"a\n[stopped: too long]": {Output: "a", ExitCode: 137, Stopped: "too long"},
	} {
		if got := report(r); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
