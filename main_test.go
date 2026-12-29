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
	for name, want := range map[string]policy.Effect{
		"main.go":         policy.Allow,
		".env.dev":        policy.Deny,
		"deploy/.env":     policy.Deny,
		".git/config":     policy.Deny,
		"certs/leto.pem":  policy.Deny,
		"home/.ssh/id_ed": policy.Deny,
	} {
		if got := e.Decide(policy.Request{Action: policy.ReadFile, Resource: name}); got.Effect != want {
			t.Errorf("%s: got %+v, want %s", name, got, want)
		}
	}
}
