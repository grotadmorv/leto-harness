package config

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/policy"
)

func write(t *testing.T, name, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o700), os.WriteFile(name, []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func TestProjectRules(t *testing.T) {
	dir, project, other := t.TempDir(), t.TempDir(), t.TempDir()
	if rules, err := ProjectRules(dir, project); rules != nil || err != nil {
		t.Errorf("no file: got %v, %v", rules, err)
	}
	file := filepath.Join(dir, "leto", "policy.json")
	write(t, file, fmt.Sprintf(`{%q:[{"id":"docs","effect":"allow","actions":["fs.write"],"pattern":"docs"}]}`, project))
	rules, err := ProjectRules(dir, project)
	if err != nil || len(rules) != 1 || rules[0].ID != "docs" || rules[0].Effect != policy.Allow || rules[0].Actions[0] != policy.WriteFile {
		t.Errorf("got %+v, %v", rules, err)
	}
	if rules, err := ProjectRules(dir, other); len(rules) != 0 || err != nil {
		t.Errorf("rules of another project: got %v, %v", rules, err)
	}
	write(t, file, `{"/x":[{"id":"a","efect":"allow"}]}`)
	if _, err := ProjectRules(dir, project); err == nil {
		t.Error("misspelled field accepted")
	}
}

func TestSettingsStayOutOfReach(t *testing.T) {
	home, project := t.TempDir(), t.TempDir()
	if _, err := ProjectRules(filepath.Join(home, ".config"), home); err == nil {
		t.Error("workspace holding the settings accepted")
	}
	write(t, filepath.Join(project, "policy.json"), `{}`)
	if err := errors.Join(os.Mkdir(filepath.Join(home, "leto"), 0o700), os.Symlink(filepath.Join(project, "policy.json"), filepath.Join(home, "leto", "policy.json"))); err != nil {
		t.Fatal(err)
	}
	if _, err := ProjectRules(home, project); err == nil {
		t.Error("settings linked from the workspace accepted")
	}
}

func TestReadEnv(t *testing.T) {
	file := filepath.Join(t.TempDir(), ".env.dev")
	if env, err := ReadEnv(file); len(env) != 0 || err != nil {
		t.Errorf("no file: got %v, %v", env, err)
	}
	write(t, file, "# comment\nA=1\nexport B=\"two=2\"\n\nC='x'\nD=\n")
	env, err := ReadEnv(file)
	if want := map[string]string{"A": "1", "B": "two=2", "C": "x", "D": ""}; err != nil || !maps.Equal(env, want) {
		t.Errorf("got %v, %v", env, err)
	}
}
