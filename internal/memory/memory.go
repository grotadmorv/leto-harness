package memory

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"unicode"
	"unicode/utf8"
)

type Scope string

const (
	Project Scope = "project"
	User    Scope = "user"
)

type Operation string

const (
	Add    Operation = "add"
	Remove Operation = "remove"
)

type Change struct {
	Scope     Scope
	Operation Operation
	Entry     string
}

var limits = map[Scope]int{Project: 2000, User: 1000}

type Store struct {
	dir   string
	files map[Scope]string
}

func Open(dir, workspace string) *Store {
	project := fmt.Sprintf("%s-%x.md", filepath.Base(workspace), sha256.Sum256([]byte(workspace)))
	return &Store{dir: dir, files: map[Scope]string{
		User:    filepath.Join(dir, "user.md"),
		Project: filepath.Join(dir, project[:len(project)-len(".md")-56]+".md"),
	}}
}

func (s *Store) Text() (string, error) {
	var b strings.Builder
	for _, scope := range []Scope{User, Project} {
		entries, err := s.load(scope)
		if err != nil {
			return "", err
		}
		if size(entries) > limits[scope] {
			return "", fmt.Errorf("%s is longer than %d characters: shorten it", s.files[scope], limits[scope])
		}
		if len(entries) > 0 {
			fmt.Fprintf(&b, "%s:\n%s", scope, render(entries))
		}
	}
	return b.String(), nil
}

func (s *Store) Prepare(c Change) (Change, error) {
	entries, err := s.load(c.Scope)
	if err != nil {
		return Change{}, err
	}
	c.Entry = strings.TrimSpace(c.Entry)
	if c.Operation == Remove {
		if c.Entry, err = find(entries, c.Entry); err != nil {
			return Change{}, err
		}
	}
	_, err = apply(entries, c)
	return c, err
}

func (s *Store) Apply(c Change) error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	lock, err := os.OpenFile(filepath.Join(s.dir, ".lock"), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX); err != nil {
		return err
	}
	entries, err := s.load(c.Scope)
	if err != nil {
		return err
	}
	if entries, err = apply(entries, c); err != nil {
		return err
	}
	temp := filepath.Join(s.dir, ".new-"+rand.Text())
	if err := os.WriteFile(temp, []byte(render(entries)), 0o600); err != nil {
		os.Remove(temp)
		return err
	}
	return os.Rename(temp, s.files[c.Scope])
}

func (s *Store) load(scope Scope) ([]string, error) {
	name, ok := s.files[scope]
	if !ok {
		return nil, fmt.Errorf("unknown scope %q: use project or user", scope)
	}
	raw, err := os.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var entries []string
	for line := range strings.Lines(string(raw)) {
		if entry := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "- ")); entry != "" {
			entries = append(entries, entry)
		}
	}
	return entries, nil
}

func apply(entries []string, c Change) ([]string, error) {
	i := slices.Index(entries, c.Entry)
	switch c.Operation {
	case Add:
		if c.Entry == "" || !utf8.ValidString(c.Entry) || strings.ContainsFunc(c.Entry, func(r rune) bool { return !unicode.IsPrint(r) }) {
			return nil, errors.New("text must be one line of plain text")
		}
		if i >= 0 {
			return nil, errors.New("already remembered")
		}
		next := append(slices.Clone(entries), c.Entry)
		if n := size(next); n > limits[c.Scope] {
			return nil, fmt.Errorf("%s memory is full (%d of %d characters needed): remove an entry first\n%s", c.Scope, n, limits[c.Scope], render(entries))
		}
		return next, nil
	case Remove:
		if i < 0 {
			return nil, errors.New("this entry is no longer there")
		}
		return slices.Delete(slices.Clone(entries), i, i+1), nil
	}
	return nil, fmt.Errorf("unknown action %q: use add or remove", c.Operation)
}

func find(entries []string, text string) (string, error) {
	if text == "" {
		return "", errors.New("text is required")
	}
	if slices.Contains(entries, text) {
		return text, nil
	}
	var found []string
	for _, e := range entries {
		if strings.Contains(e, text) {
			found = append(found, e)
		}
	}
	if len(found) != 1 {
		return "", fmt.Errorf("text matches %d entries, it must match exactly one\n%s", len(found), render(entries))
	}
	return found[0], nil
}

func render(entries []string) string {
	var b strings.Builder
	for _, e := range entries {
		b.WriteString("- " + e + "\n")
	}
	return b.String()
}

func size(entries []string) int { return utf8.RuneCountInString(render(entries)) }
