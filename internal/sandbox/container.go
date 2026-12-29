package sandbox

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	startTimeout = 10 * time.Second
	stopTimeout  = 5 * time.Second
)

type container struct {
	id, bundle, state string
	hidden            secrets
	cmd               *exec.Cmd
	stdin             io.WriteCloser
	stdout            *os.File
	pid               int
	exited            chan struct{}
}

func (s *Sandbox) start(hidden secrets, writable bool) (*container, error) {
	id := "leto-" + strings.ToLower(rand.Text()[:12])
	c := &container{
		id:     id,
		bundle: filepath.Join(s.runtimeDir, id),
		state:  filepath.Join(s.runtimeDir, "state"),
		hidden: hidden,
		exited: make(chan struct{}),
	}
	spec, err := toSpec(s.cfg, id, hidden, writable, identity{os.Getuid(), os.Getgid()}, runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(spec)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(c.bundle, 0o700); err != nil {
		return nil, err
	}
	if err := os.WriteFile(filepath.Join(c.bundle, "config.json"), raw, 0o600); err != nil {
		os.RemoveAll(c.bundle)
		return nil, err
	}
	if err := c.launch(); err != nil {
		os.RemoveAll(c.bundle)
		return nil, err
	}
	if err := c.waitReady(); err != nil {
		c.kill()
		return nil, err
	}
	return c, nil
}

func (c *container) launch() error {
	out, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer w.Close()
	c.stdout = out
	pidFile := filepath.Join(c.bundle, "pid")
	c.cmd = exec.Command("runc", "--root", c.state, "--systemd-cgroup", "run", "--bundle", c.bundle, "--pid-file", pidFile, c.id)
	c.cmd.Stdout, c.cmd.Stderr = w, w
	c.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if c.stdin, err = c.cmd.StdinPipe(); err != nil {
		out.Close()
		return err
	}
	if err := c.cmd.Start(); err != nil {
		out.Close()
		return err
	}
	go func() {
		c.cmd.Wait()
		os.RemoveAll(c.bundle)
		close(c.exited)
	}()
	return nil
}

func (c *container) waitReady() error {
	c.stdout.SetReadDeadline(time.Now().Add(startTimeout))
	defer c.stdout.SetReadDeadline(time.Time{})
	first := make([]byte, len(readyLine))
	if n, err := io.ReadFull(c.stdout, first); err != nil || string(first) != readyLine {
		rest, _ := io.ReadAll(io.LimitReader(c.stdout, 4<<10))
		return fmt.Errorf("sandbox: runc did not start: %s%s", first[:n], strings.TrimSpace(string(rest)))
	}
	raw, err := os.ReadFile(filepath.Join(c.bundle, "pid"))
	if err != nil {
		return err
	}
	c.pid, err = strconv.Atoi(strings.TrimSpace(string(raw)))
	return err
}

func (c *container) run(ctx context.Context, command string, timeout time.Duration) (Result, error) {
	ctx, cancel := context.WithTimeoutCause(ctx, timeout, errTimeout)
	defer cancel()
	release := context.AfterFunc(ctx, c.kill)
	defer release()
	defer c.stdout.Close()

	_, err := io.WriteString(c.stdin, command)
	if err := errors.Join(err, c.stdin.Close()); err != nil {
		c.kill()
		return Result{}, fmt.Errorf("sandbox: send command: %w", err)
	}

	var out output
	flooded := false
	buf := make([]byte, 32<<10)
	for {
		n, err := c.stdout.Read(buf)
		out.add(buf[:n])
		if out.total > maxOutput && !flooded {
			flooded = true
			c.kill()
		}
		if err != nil {
			break
		}
	}
	<-c.exited

	result := Result{Output: out.String(), ExitCode: c.cmd.ProcessState.ExitCode()}
	switch {
	case flooded:
		result.Stopped = "too much output"
	case context.Cause(ctx) == errTimeout:
		result.Stopped = "timed out after " + timeout.String()
	case ctx.Err() != nil:
		return Result{}, ctx.Err()
	}
	return result, nil
}

func (c *container) kill() {
	select {
	case <-c.exited:
		return
	default:
	}
	if c.pid > 0 {
		syscall.Kill(c.pid, syscall.SIGKILL)
		select {
		case <-c.exited:
			return
		case <-time.After(stopTimeout):
		}
	}
	exec.Command("runc", "--root", c.state, "--systemd-cgroup", "delete", "--force", c.id).Run()
	c.cmd.Process.Kill()
	<-c.exited
}

func (c *container) discard() {
	c.kill()
	c.stdin.Close()
	c.stdout.Close()
}
