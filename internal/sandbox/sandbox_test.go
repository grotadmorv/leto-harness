package sandbox

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func open(t testing.TB, limits Limits) (*Sandbox, string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, content := range map[string]string{"a.txt": "public\n", ".env.dev": "SECRET=1\n", "deploy/.env": "SECRET=2\n", ".git/config": "SECRET=3\n"} {
		full := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(full), 0o700), os.WriteFile(full, []byte(content), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	s, err := Open(Config{
		Rootfs:    filepath.Join(home, ".local/share/leto/rootfs"),
		Workspace: dir,
		Hidden: func(name string) bool {
			base := filepath.Base(name)
			return strings.HasPrefix(base, ".env") || base == ".git"
		},
		Limits: limits,
	})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(s.Close)
	return s, dir
}

var normal = Limits{Memory: 64 << 20, Processes: 32, Timeout: 10 * time.Second}

func sh(t *testing.T, s *Sandbox, command string) Result {
	t.Helper()
	r, err := s.Exec(t.Context(), command, true)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestExec(t *testing.T) {
	t.Parallel()
	s, dir := open(t, normal)
	if r := sh(t, s, "cat a.txt; echo oops >&2; echo made > b.txt; exit 3"); r != (Result{Output: "public\noops\n", ExitCode: 3}) {
		t.Errorf("got %+v", r)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "b.txt")); string(got) != "made\n" {
		t.Errorf("b.txt = %q, %v", got, err)
	}
	if r := sh(t, s, "touch /tmp/mark; export X=1"); r.ExitCode != 0 {
		t.Errorf("got %+v", r)
	}
	if r := sh(t, s, `ls /tmp; echo "x=$X"`); r.Output != "x=\n" {
		t.Errorf("state leaked between commands: %+v", r)
	}
}

func TestIsolation(t *testing.T) {
	t.Parallel()
	s, _ := open(t, normal)
	for command, want := range map[string]string{
		"cat .env.dev deploy/.env; ls -A .git":                                               "",
		"tail -n +3 /proc/net/dev | cut -d: -f1 | tr -d ' '":                                 "lo\n",
		"wget -q -T 2 -O- http://1.1.1.1 2>/dev/null || echo offline":                        "offline\n",
		"touch /etc/x 2>/dev/null || echo readonly":                                          "readonly\n",
		"grep -E '^(CapEff|CapBnd|NoNewPrivs|Seccomp):' /proc/self/status | tr -s '\\t' ' '": "CapEff: 0000000000000000\nCapBnd: 0000000000000000\nNoNewPrivs: 1\nSeccomp: 2\n",
		"unshare -U true 2>/dev/null || echo refused":                                        "refused\n",
		"mv .env.dev x 2>/dev/null || rm -f .env.dev 2>/dev/null || echo held":               "held\n",
		"ls -d /home/* /root/* 2>/dev/null | wc -l":                                          "0\n",
	} {
		if r := sh(t, s, command); r.Output != want {
			t.Errorf("%s\ngot  %q\nwant %q", command, r.Output, want)
		}
	}
}

func TestReadOnly(t *testing.T) {
	t.Parallel()
	s, dir := open(t, normal)
	r, err := s.Exec(t.Context(), "cat a.txt .env.dev; rm -f a.txt; echo x > new; echo x > deploy/new; chmod 777 a.txt; touch /tmp/ok && echo tmp", false)
	if err != nil || !strings.HasPrefix(r.Output, "public\n") || !strings.HasSuffix(r.Output, "tmp\n") || strings.Contains(r.Output, "SECRET") {
		t.Errorf("got %+v, %v", r, err)
	}
	for name, kept := range map[string]bool{"a.txt": true, "new": false, "deploy/new": false} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != kept {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestSecretsChangedWhileWarm(t *testing.T) {
	t.Parallel()
	s, dir := open(t, normal)
	wait := func() {
		s.Warm(true)
		w := <-s.spares[true]
		if w.err != nil {
			t.Fatal(w.err)
		}
		s.spares[true] <- w
	}
	secret := filepath.Join(dir, ".env.dev")

	wait()
	if err := errors.Join(os.WriteFile(secret+".tmp", []byte("SECRET=new"), 0o600), os.Rename(secret+".tmp", secret)); err != nil {
		t.Fatal(err)
	}
	if r := sh(t, s, "cat .env.dev"); r.Output != "" {
		t.Errorf("replaced secret leaked: %q", r.Output)
	}

	wait()
	if err := os.WriteFile(filepath.Join(dir, ".env.prod"), []byte("SECRET=late"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := sh(t, s, "cat .env.prod"); r.Output != "" {
		t.Errorf("new secret leaked: %q", r.Output)
	}
}

func TestLimits(t *testing.T) {
	t.Parallel()
	s, _ := open(t, Limits{Memory: 32 << 20, Processes: 16, Timeout: 700 * time.Millisecond})
	begin := time.Now()
	if r := sh(t, s, "echo begin; sleep 60 & while :; do :; done"); r.Output != "begin\n" || r.Stopped != "timed out after 700ms" {
		t.Errorf("loop: got %+v", r)
	}
	if d := time.Since(begin); d > 3*time.Second {
		t.Errorf("loop stopped after %v", d)
	}
	if r := sh(t, s, "head -c 100m /dev/zero | tail >/dev/null; echo status $?"); strings.Contains(r.Output, "status 0") {
		t.Errorf("memory: got %+v", r)
	}
	if r := sh(t, s, "for i in $(seq 40); do sleep 5 & done; echo all"); strings.Contains(r.Output, "all") && !strings.Contains(r.Output, "fork") {
		t.Errorf("processes: got %+v", r)
	}
	if r := sh(t, s, "yes"); r.Stopped != "too much output" || len(r.Output) > keepHead+keepTail+100 {
		t.Errorf("flood: stopped %q with %d bytes", r.Stopped, len(r.Output))
	}
}

func TestCancelAndClose(t *testing.T) {
	t.Parallel()
	s, _ := open(t, normal)
	s.runtimeDir = filepath.Join(s.runtimeDir, "test-"+filepath.Base(t.TempDir())+time.Now().Format("150405.000000"))
	defer os.RemoveAll(s.runtimeDir)
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if _, err := s.Exec(ctx, "sleep 60", true); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
	s.Close()
	for _, pattern := range []string{"leto-*", "state/*"} {
		if left, _ := filepath.Glob(filepath.Join(s.runtimeDir, pattern)); len(left) != 0 {
			t.Errorf("left behind: %v", left)
		}
	}
}

func BenchmarkExecWarm(b *testing.B) {
	s, _ := open(b, normal)
	for b.Loop() {
		b.StopTimer()
		s.Warm(false)
		s.spares[false] <- <-s.spares[false]
		b.StartTimer()
		if _, err := s.Exec(b.Context(), "true", false); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkExecCold(b *testing.B) {
	s, _ := open(b, normal)
	for b.Loop() {
		b.StopTimer()
		if spare := s.spares[false]; spare != nil {
			(<-spare).container.discard()
			delete(s.spares, false)
		}
		b.StartTimer()
		if _, err := s.Exec(b.Context(), "true", false); err != nil {
			b.Fatal(err)
		}
	}
}
