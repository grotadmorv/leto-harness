package session

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/grotadmorv/leto-harness/internal/message"
)

var ErrNone = errors.New("session: no saved conversation for this project")

type Session struct {
	ID        string
	dir       string
	workspace string
	file      *os.File
	saved     int
}

func New(dir, workspace string) *Session {
	return &Session{ID: rand.Text(), dir: projectDir(dir, workspace), workspace: workspace}
}

func Latest(dir, workspace string) (*Session, []message.Message, error) {
	files, err := filepath.Glob(filepath.Join(projectDir(dir, workspace), "*.jsonl"))
	if err != nil {
		return nil, nil, err
	}
	if len(files) == 0 {
		return nil, nil, ErrNone
	}
	name := files[len(files)-1]
	file, err := os.OpenFile(name, os.O_RDWR|os.O_APPEND, 0)
	if err != nil {
		return nil, nil, err
	}
	s := &Session{workspace: workspace, file: file}
	history, err := s.load(name)
	if err != nil {
		file.Close()
		return nil, nil, fmt.Errorf("%s: %w", name, err)
	}
	s.saved = len(history)
	return s, history, nil
}

func projectDir(dir, workspace string) string {
	return filepath.Join(dir, fmt.Sprintf("%x", sha256.Sum256([]byte(workspace)))[:16])
}

func (s *Session) load(name string) ([]message.Message, error) {
	if err := lock(s.file); err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(name)
	if err != nil {
		return nil, err
	}
	complete := raw[:bytes.LastIndexByte(raw, '\n')+1]
	var history []message.Message
	for line := range bytes.Lines(complete) {
		var r record
		if err := json.Unmarshal(line, &r); err != nil {
			return nil, err
		}
		messages, err := decode(r.Messages)
		if err != nil {
			return nil, err
		}
		switch r.Kind {
		case kindStart:
			if r.Version != version || r.Workspace != s.workspace {
				return nil, errors.New("session: made by another version or for another project")
			}
			s.ID = r.ID
		case kindTurn:
			history = append(history, messages...)
		case kindCompaction:
			history = messages
		default:
			return nil, fmt.Errorf("session: unknown record %q", r.Kind)
		}
	}
	if s.ID == "" {
		return nil, errors.New("session: the first line is missing")
	}
	if len(complete) < len(raw) {
		return history, s.file.Truncate(int64(len(complete)))
	}
	return history, nil
}

func (s *Session) Append(history []message.Message) error {
	if len(history) <= s.saved {
		return nil
	}
	return s.write(kindTurn, history[s.saved:], len(history))
}

func (s *Session) Compact(history []message.Message) error {
	return s.write(kindCompaction, history, len(history))
}

func (s *Session) write(kind string, messages []message.Message, saved int) error {
	if s.file == nil {
		if err := s.create(); err != nil {
			return err
		}
	}
	encoded, err := encode(messages)
	if err != nil {
		return err
	}
	if err := s.writeLine(record{Kind: kind, Messages: encoded}); err != nil {
		return err
	}
	s.saved = saved
	return nil
}

func (s *Session) create() error {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return err
	}
	name := time.Now().UTC().Format("20060102T150405.000") + "-" + s.ID + ".jsonl"
	file, err := os.OpenFile(filepath.Join(s.dir, name), os.O_WRONLY|os.O_APPEND|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	s.file = file
	return errors.Join(lock(file), s.writeLine(record{Kind: kindStart, Version: version, ID: s.ID, Workspace: s.workspace}))
}

func (s *Session) writeLine(r record) error {
	r.Time = time.Now().UTC().Format(time.RFC3339)
	line, err := json.Marshal(r)
	if err != nil {
		return err
	}
	info, err := s.file.Stat()
	if err != nil {
		return err
	}
	if _, err := s.file.Write(append(line, '\n')); err != nil {
		return errors.Join(err, s.file.Truncate(info.Size()))
	}
	return nil
}

func lock(file *os.File) error {
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return errors.New("session: this conversation is open in another leto")
	}
	return nil
}

func (s *Session) Close() error {
	if s.file == nil {
		return nil
	}
	return s.file.Close()
}
