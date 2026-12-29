package skill

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := errors.Join(os.MkdirAll(filepath.Join(dir, name), 0o700), os.WriteFile(filepath.Join(dir, name, "SKILL.md"), []byte(content), 0o600)); err != nil {
		t.Fatal(err)
	}
}

func TestLoad(t *testing.T) {
	dir := t.TempDir()
	if skills, problems := Load(filepath.Join(dir, "none")); skills != nil || problems != nil {
		t.Errorf("no folder: got %v, %v", skills, problems)
	}
	write(t, dir, "commit", "---\nname: commit\ndescription: Write: a message\nmetadata:\n  author: me\n---\n# Steps\n---\nend\n")
	write(t, dir, "deploy", "\ufeff---\r\nname: \"deploy\"\r\ndescription: >\r\n  Ship it,\r\n  carefully\r\n---\r\nGo\r\n")
	for name, content := range map[string]string{
		"no-header":      "# hello",
		"not-closed":     "---\nname: not-closed\ndescription: x\n",
		"other":          "---\nname: another\ndescription: x\n---\nbody",
		"Upper":          "---\nname: Upper\ndescription: x\n---\nbody",
		"no-description": "---\nname: no-description\n---\nbody",
		"no-body":        "---\nname: no-body\ndescription: x\n---\n",
		"too-big":        "---\nname: too-big\ndescription: x\n---\n" + strings.Repeat("x", maxFile),
	} {
		write(t, dir, name, content)
	}
	if err := os.Mkdir(filepath.Join(dir, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	skills, problems := Load(dir)
	want := []Skill{{"commit", "Write: a message", "# Steps\n---\nend"}, {"deploy", "Ship it, carefully", "Go"}}
	if !slices.Equal(skills, want) {
		t.Errorf("got %+v", skills)
	}
	if len(problems) != 7 {
		t.Errorf("%d problems: %v", len(problems), problems)
	}
}

func TestIndexStaysSmall(t *testing.T) {
	var skills []Skill
	for i := range 40 {
		skills = append(skills, Skill{Name: fmt.Sprintf("skill-%d", i), Description: strings.Repeat("é", 500)})
	}
	got := Index(skills)
	if len(got) > maxIndex+40*20 || strings.Count(got, "\n") != 40 {
		t.Errorf("index has %d bytes and %d lines", len(got), strings.Count(got, "\n"))
	}
	if Index(nil) != "" {
		t.Error("an empty index costs tokens")
	}
}
