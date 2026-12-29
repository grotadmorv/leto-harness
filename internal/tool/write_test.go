package tool

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/grotadmorv/leto-harness/internal/agent"
)

func run(t *testing.T, tool agent.Tool, args map[string]string) (string, error) {
	t.Helper()
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	op, err := tool.Plan(string(raw))
	if err != nil {
		return "", err
	}
	return op.Run(t.Context())
}

func content(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestWriteFile(t *testing.T) {
	r, dir := workspace(t)
	w := WriteFile{r.Workspace}
	if _, err := run(t, w, map[string]string{"path": "new/deep/b.txt", "content": "hi\n"}); err != nil {
		t.Fatal(err)
	}
	if got := content(t, filepath.Join(dir, "new/deep/b.txt")); got != "hi\n" {
		t.Errorf("content = %q", got)
	}
	if err := os.Symlink("nowhere", filepath.Join(dir, "dangling")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("..", filepath.Join(dir, "up")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a.txt", "escape", "dangling", "dangling/x", "up/x", "../x", "/tmp/leto-x", "a.txt/x", "."} {
		if _, err := run(t, w, map[string]string{"path": name, "content": "x"}); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if got := content(t, filepath.Join(dir, "a.txt")); got != "one\ntwo\nthree\n" {
		t.Errorf("a.txt was changed: %q", got)
	}
}

func TestWriteThroughLinkIsJudgedOnTheRealPath(t *testing.T) {
	r, dir := workspace(t)
	if err := os.Mkdir(filepath.Join(dir, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(".git", filepath.Join(dir, "docs")); err != nil {
		t.Fatal(err)
	}
	op, err := WriteFile{r.Workspace}.Plan(`{"path":"docs/hooks/x","content":""}`)
	if err != nil {
		t.Fatal(err)
	}
	if op.Access.Resource != ".git/hooks/x" {
		t.Errorf("policy sees %q", op.Access.Resource)
	}
}

func TestEditFile(t *testing.T) {
	r, dir := workspace(t)
	e, name := EditFile{r.Workspace}, filepath.Join(dir, "a.txt")
	if err := os.Chmod(name, 0o750); err != nil {
		t.Fatal(err)
	}
	if _, err := run(t, e, map[string]string{"path": "a.txt", "old": "two", "new": "2"}); err != nil {
		t.Fatal(err)
	}
	if got := content(t, name); got != "one\n2\nthree\n" {
		t.Errorf("content = %q", got)
	}
	if info, err := os.Stat(name); err != nil || info.Mode().Perm() != 0o750 {
		t.Errorf("mode = %v, %v", info.Mode(), err)
	}
	for _, args := range []map[string]string{
		{"path": "a.txt", "old": "absent", "new": "x"},
		{"path": "a.txt", "old": "\n", "new": "x"},
		{"path": "a.txt", "old": "", "new": "x"},
		{"path": "a.txt", "old": "one", "new": "one"},
		{"path": "a.txt", "old": "one"},
		{"path": "missing", "old": "a", "new": "b"},
		{"path": "escape", "old": "private", "new": "public"},
	} {
		if _, err := run(t, e, args); err == nil {
			t.Errorf("%v: accepted", args)
		}
	}
	if got := content(t, name); got != "one\n2\nthree\n" {
		t.Errorf("a refused edit changed the file: %q", got)
	}
	left, err := filepath.Glob(filepath.Join(dir, ".leto-*"))
	if err != nil || len(left) != 0 {
		t.Errorf("temporary files left: %v, %v", left, err)
	}
}

func TestEditFailsWhenTheApprovedTextIsGone(t *testing.T) {
	r, dir := workspace(t)
	op, err := EditFile{r.Workspace}.Plan(`{"path":"a.txt","old":"two","new":"2"}`)
	if err != nil {
		t.Fatal(err)
	}
	if op.Preview != "- two\n+ 2\n" {
		t.Errorf("preview = %q", op.Preview)
	}
	name := filepath.Join(dir, "a.txt")
	if err := os.WriteFile(name, []byte("changed by hand\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := op.Run(t.Context()); err == nil || !strings.Contains(err.Error(), "0 times") {
		t.Errorf("got %v", err)
	}
	if got := content(t, name); got != "changed by hand\n" {
		t.Errorf("content = %q", got)
	}
}
