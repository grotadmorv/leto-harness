package tool

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func workspace(t *testing.T) (ReadFile, string) {
	t.Helper()
	base := t.TempDir()
	dir := filepath.Join(base, "work")
	write := func(name, content string) {
		if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	write(filepath.Join(base, "outside"), "private")
	write(filepath.Join(dir, "a.txt"), "one\ntwo\nthree\n")
	write(filepath.Join(dir, ".env"), "KEY=1")
	write(filepath.Join(dir, "bin"), "\x00\x01")
	write(filepath.Join(dir, "empty"), "")
	write(filepath.Join(dir, "long"), strings.Repeat("x\n", 450))
	write(filepath.Join(dir, "wide"), strings.Repeat("x", maxReadBytes+1))
	for link, target := range map[string]string{"escape": "../outside", "alias": ".env"} {
		if err := os.Symlink(target, filepath.Join(dir, link)); err != nil {
			t.Fatal(err)
		}
	}
	w, err := OpenWorkspace(dir)
	if err != nil {
		t.Fatal(err)
	}
	return ReadFile{w}, dir
}

func TestReadFile(t *testing.T) {
	f, dir := workspace(t)
	for args, want := range map[string]string{
		`{"path":"a.txt"}`:                               "lines 1-3 of 3\none\ntwo\nthree\n",
		`{"path":"a.txt","start":3}`:                     "lines 3-3 of 3\nthree\n",
		`{"path":"` + filepath.Join(dir, "a.txt") + `"}`: "lines 1-3 of 3\none\ntwo\nthree\n",
		`{"path":"empty"}`:                               "empty file",
		`{"path":"long","start":201}`:                    "lines 201-400 of 450\n" + strings.Repeat("x\n", 200),
	} {
		op, err := f.Plan(args)
		if err != nil {
			t.Errorf("%s: %v", args, err)
			continue
		}
		if got, err := op.Run(t.Context()); err != nil || got != want {
			t.Errorf("%s: got %q, %v", args, got, err)
		}
	}
}

func TestReadFileRefusals(t *testing.T) {
	f, _ := workspace(t)
	for _, args := range []string{
		``, `{}`, `[]`, `{"path":"a.txt","start":0}`, `{"path":"a.txt","mode":"w"}`,
		`{"path":"missing"}`, `{"path":"../outside"}`, `{"path":"/etc/passwd"}`, `{"path":"escape"}`,
		`{"path":"."}`, `{"path":"bin"}`, `{"path":"wide"}`, `{"path":"a.txt","start":4}`,
	} {
		op, err := f.Plan(args)
		if err != nil {
			continue
		}
		if out, err := op.Run(t.Context()); err == nil {
			t.Errorf("%s: accepted, got %q", args, out)
		}
	}
}

func TestPolicySeesTheRealPath(t *testing.T) {
	f, _ := workspace(t)
	for _, name := range []string{".env", "alias", "./x/../.env"} {
		op, err := f.Plan(`{"path":"` + name + `"}`)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if op.Access.Resource != ".env" {
			t.Errorf("%s: policy sees %q", name, op.Access.Resource)
		}
	}
}

func TestRelativeWorkspaceAcceptsAbsolutePath(t *testing.T) {
	_, dir := workspace(t)
	t.Chdir(dir)
	w, err := OpenWorkspace(".")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (ReadFile{w}).Plan(`{"path":"` + filepath.Join(dir, "a.txt") + `"}`); err != nil {
		t.Error(err)
	}
}
