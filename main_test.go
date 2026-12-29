package main

import (
	"os"
	"strings"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/policy"
	"github.com/grotadmorv/leto-harness/internal/tool"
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
		if got := isSecret(e, name); got != (want.read == policy.Deny) {
			t.Errorf("isSecret(%s) = %v", name, got)
		}
		if got := e.Decide(policy.Request{Action: policy.ReadFile, Resource: name}); got.Effect != want.read {
			t.Errorf("read %s: got %+v, want %s", name, got, want.read)
		}
		if got := e.Decide(policy.Request{Action: policy.WriteFile, Resource: name}); got.Effect != want.write {
			t.Errorf("write %s: got %+v, want %s", name, got, want.write)
		}
	}
}

func TestOnlyWritingCommandsNeedApproval(t *testing.T) {
	e, err := policy.New(rules...)
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"ls", "ls /tmp", "/bin/ls\npwd", "/"} {
		if got := e.Decide(policy.Request{Action: policy.Execute, Resource: command}); got.Effect != policy.Ask {
			t.Errorf("%q: got %+v", command, got)
		}
		if got := e.Decide(policy.Request{Action: policy.Explore, Resource: command}); got.Effect != policy.Allow {
			t.Errorf("read-only %q: got %+v", command, got)
		}
	}
}

func TestProjectInstructions(t *testing.T) {
	t.Chdir(t.TempDir())
	e, err := policy.New(rules...)
	if err != nil {
		t.Fatal(err)
	}
	w, err := tool.OpenWorkspace(".")
	if err != nil {
		t.Fatal(err)
	}
	if got, err := projectInstructions(e, w); got != "" || err != nil {
		t.Errorf("no file: got %q, %v", got, err)
	}
	if err := os.WriteFile(".env.dev", []byte("KEY=1"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".env.dev", "AGENTS.md"); err != nil {
		t.Fatal(err)
	}
	if got, err := projectInstructions(e, w); err == nil {
		t.Errorf("secret sent as instructions: %q", got)
	}
	os.Remove("AGENTS.md")
	if err := os.WriteFile("AGENTS.md", []byte("use tabs"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := projectInstructions(e, w); err != nil || !strings.Contains(got, "use tabs") {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestForbiddenSkillsAreNotListed(t *testing.T) {
	t.Chdir(t.TempDir())
	dir := t.TempDir()
	for _, name := range []string{"commit", "deploy"} {
		if err := os.Mkdir(dir+"/"+name, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dir+"/"+name+"/SKILL.md", []byte("---\nname: "+name+"\ndescription: d\n---\nbody"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	e, err := policy.New(rules...)
	if err == nil {
		e, err = e.Override(policy.Rule{ID: "no-deploy", Effect: policy.Deny, Actions: []policy.Action{policy.ReadSkill}, Pattern: "deploy"})
	}
	if err != nil {
		t.Fatal(err)
	}
	if got, err := loadSkills(e, dir); err != nil || len(got) != 1 || got[0].Name != "commit" {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := loadSkills(e, "skills"); err == nil {
		t.Error("skills inside the project accepted")
	}
}
