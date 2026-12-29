package main

import (
	"testing"

	"github.com/grotadmorv/leto-harness/internal/policy"
)

func TestRulesProtectSecrets(t *testing.T) {
	e, err := policy.New(rules...)
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]struct{ read, write policy.Effect }{
		"main.go":         {policy.Allow, policy.Ask},
		".env.dev":        {policy.Deny, policy.Deny},
		"deploy/.env":     {policy.Deny, policy.Deny},
		".git/hooks/x":    {policy.Deny, policy.Deny},
		"certs/leto.pem":  {policy.Deny, policy.Deny},
		"home/.ssh/id_ed": {policy.Deny, policy.Deny},
	} {
		if got := e.Decide(policy.Request{Action: policy.ReadFile, Resource: name}); got.Effect != want.read {
			t.Errorf("read %s: got %+v, want %s", name, got, want.read)
		}
		if got := e.Decide(policy.Request{Action: policy.WriteFile, Resource: name}); got.Effect != want.write {
			t.Errorf("write %s: got %+v, want %s", name, got, want.write)
		}
	}
}
