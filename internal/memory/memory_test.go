package memory

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func change(t *testing.T, s *Store, scope Scope, op Operation, text string) error {
	t.Helper()
	c, err := s.Prepare(Change{scope, op, text})
	if err != nil {
		return err
	}
	return s.Apply(c)
}

func text(t *testing.T, s *Store) string {
	t.Helper()
	got, err := s.Text()
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMemory(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "memory")
	s := Open(dir, "/work/app")
	if got := text(t, s); got != "" {
		t.Errorf("empty memory = %q", got)
	}
	for _, c := range []Change{{Project, Add, "tests run with make check"}, {User, Add, " answers in French "}, {Project, Add, "port 9000 is forbidden"}} {
		if err := change(t, s, c.Scope, c.Operation, c.Entry); err != nil {
			t.Fatal(err)
		}
	}
	if want := "user:\n- answers in French\nproject:\n- tests run with make check\n- port 9000 is forbidden\n"; text(t, Open(dir, "/work/app")) != want {
		t.Errorf("got %q", text(t, s))
	}
	if got := text(t, Open(dir, "/other/app")); strings.Contains(got, "9000") || !strings.Contains(got, "French") {
		t.Errorf("another project sees %q", got)
	}
	if err := change(t, s, Project, Remove, "9000"); err != nil {
		t.Fatal(err)
	}
	if got := text(t, s); strings.Contains(got, "9000") || !strings.Contains(got, "make check") {
		t.Errorf("after remove: %q", got)
	}
}

func TestRefusedChanges(t *testing.T) {
	s := Open(t.TempDir(), "/work/app")
	for _, e := range []string{"alpha one", "alpha two"} {
		if err := change(t, s, Project, Add, e); err != nil {
			t.Fatal(err)
		}
	}
	before := text(t, s)
	for _, c := range []Change{
		{Project, Add, ""}, {Project, Add, "two\nlines"}, {Project, Add, "hidden\u202e"}, {Project, Add, "alpha one"},
		{Project, Add, strings.Repeat("x", limits[Project])}, {Project, Remove, "alpha"}, {Project, Remove, "beta"}, {Project, Remove, ""},
		{"team", Add, "x"}, {Project, "replace", "x"},
	} {
		if err := change(t, s, c.Scope, c.Operation, c.Entry); err == nil {
			t.Errorf("%+v: accepted", c)
		}
	}
	if got := text(t, s); got != before {
		t.Errorf("memory changed: %q", got)
	}
}

func TestEditedByHandWhileWaiting(t *testing.T) {
	s := Open(t.TempDir(), "/work/app")
	if err := change(t, s, User, Add, "old"); err != nil {
		t.Fatal(err)
	}
	c, err := s.Prepare(Change{User, Remove, "old"})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.files[User], []byte("mine\n\n- also mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(c); err == nil {
		t.Error("removed an entry that was gone")
	}
	if got := text(t, s); got != "user:\n- mine\n- also mine\n" {
		t.Errorf("got %q", got)
	}
}

func TestConcurrentWritersLoseNothing(t *testing.T) {
	dir := t.TempDir()
	var wg sync.WaitGroup
	for _, name := range strings.Split("abcdefghij", "") {
		wg.Go(func() {
			if err := Open(dir, "/work/app").Apply(Change{Project, Add, "entry " + name}); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := strings.Count(text(t, Open(dir, "/work/app")), "entry"); n != 10 {
		t.Errorf("%d entries, want 10", n)
	}
}
