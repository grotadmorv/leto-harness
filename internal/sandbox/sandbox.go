package sandbox

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

var errTimeout = errors.New("sandbox: timeout")

type Config struct {
	Rootfs    string
	Workspace string
	Hidden    func(path string) bool
	Limits    Limits
}

type Limits struct {
	Memory    int64
	Processes int64
	Timeout   time.Duration
}

type Result struct {
	Output   string
	ExitCode int
	Stopped  string
}

type Sandbox struct {
	cfg        Config
	runtimeDir string

	mu     sync.Mutex
	spares map[bool]chan warmed
	closed bool
}

type warmed struct {
	container *container
	err       error
}

func Open(cfg Config) (*Sandbox, error) {
	if _, err := exec.LookPath("runc"); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(filepath.Join(cfg.Rootfs, "bin", "sh")); err != nil {
		return nil, fmt.Errorf("sandbox: no root filesystem in %s, run scripts/rootfs.sh", cfg.Rootfs)
	}
	rootfs, err := filepath.EvalSymlinks(cfg.Rootfs)
	if err != nil {
		return nil, err
	}
	cfg.Rootfs = rootfs
	workspace, err := filepath.Abs(cfg.Workspace)
	if err != nil {
		return nil, err
	}
	if cfg.Workspace, err = filepath.EvalSymlinks(workspace); err != nil {
		return nil, err
	}
	base := os.Getenv("XDG_RUNTIME_DIR")
	if base == "" {
		return nil, errors.New("sandbox: XDG_RUNTIME_DIR is not set")
	}
	return &Sandbox{cfg: cfg, runtimeDir: filepath.Join(base, "leto"), spares: map[bool]chan warmed{}}, nil
}

func (s *Sandbox) Warm(writable bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.spares[writable] != nil {
		return
	}
	spare := make(chan warmed, 1)
	s.spares[writable] = spare
	go func() {
		hidden, err := findSecrets(s.cfg.Workspace, s.cfg.Hidden)
		if err != nil {
			spare <- warmed{err: err}
			return
		}
		c, err := s.start(hidden, writable)
		spare <- warmed{c, err}
	}()
}

func (s *Sandbox) Exec(ctx context.Context, command string, writable bool) (Result, error) {
	c, err := s.take(writable)
	if err != nil {
		return Result{}, err
	}
	defer s.Warm(false)
	return c.run(ctx, command, s.cfg.Limits.Timeout)
}

func (s *Sandbox) take(writable bool) (*container, error) {
	s.mu.Lock()
	spare := s.spares[writable]
	delete(s.spares, writable)
	s.mu.Unlock()

	var ready *container
	if spare != nil {
		ready = (<-spare).container
	}
	hidden, err := findSecrets(s.cfg.Workspace, s.cfg.Hidden)
	if ready != nil {
		if err == nil && ready.usable(hidden) {
			return ready, nil
		}
		go ready.discard()
	}
	if err != nil {
		return nil, err
	}
	return s.start(hidden, writable)
}

func (c *container) usable(hidden secrets) bool {
	select {
	case <-c.exited:
		return false
	default:
		return maps.Equal(c.hidden, hidden)
	}
}

func (s *Sandbox) Close() {
	s.mu.Lock()
	spares := s.spares
	s.spares, s.closed = nil, true
	s.mu.Unlock()
	for _, spare := range spares {
		if w := <-spare; w.container != nil {
			w.container.discard()
		}
	}
}
