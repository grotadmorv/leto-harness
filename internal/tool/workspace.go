package tool

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

const maxFileSize = 1 << 20

var (
	errOutside  = errors.New("path is outside the workspace")
	errNotFound = errors.New("file not found")
)

type Workspace struct {
	dir  string
	root *os.Root
}

func OpenWorkspace(dir string) (*Workspace, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(real)
	if err != nil {
		return nil, err
	}
	return &Workspace{dir: real, root: root}, nil
}

func (w *Workspace) resolve(name string) (string, error) {
	if name == "" {
		return "", errors.New("path is required")
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(w.dir, name)
	}
	name = filepath.Clean(name)
	if _, err := w.relative(name); err != nil {
		return "", err
	}
	missing := ""
	for {
		real, err := filepath.EvalSymlinks(name)
		if err == nil {
			return w.relative(filepath.Join(real, missing))
		}
		if _, lerr := os.Lstat(name); !errors.Is(err, fs.ErrNotExist) || !errors.Is(lerr, fs.ErrNotExist) {
			return "", errors.New("path cannot be resolved")
		}
		missing = filepath.Join(filepath.Base(name), missing)
		name = filepath.Dir(name)
	}
}

func (w *Workspace) relative(name string) (string, error) {
	rel, err := filepath.Rel(w.dir, name)
	if err != nil || !filepath.IsLocal(rel) {
		return "", errOutside
	}
	return rel, nil
}

func (w *Workspace) readText(name string) (string, error) {
	info, err := w.root.Lstat(name)
	if err != nil {
		return "", errNotFound
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	file, err := w.root.Open(name)
	if err != nil {
		return "", errors.New("cannot open file")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, maxFileSize+1))
	if err != nil {
		return "", errors.New("cannot read file")
	}
	if len(data) > maxFileSize {
		return "", errors.New("file is larger than 1 MiB")
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", errors.New("not a text file")
	}
	return string(data), nil
}

func (w *Workspace) create(name, content string) error {
	if err := w.root.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		return fmt.Errorf("cannot create directory: %w", err)
	}
	return w.writeNew(name, content, 0o644)
}

func (w *Workspace) replace(name, content string) error {
	info, err := w.root.Lstat(name)
	if err != nil {
		return errNotFound
	}
	temp := filepath.Join(filepath.Dir(name), ".leto-"+rand.Text())
	if err := w.writeNew(temp, content, info.Mode().Perm()); err != nil {
		return err
	}
	if err := w.root.Rename(temp, name); err != nil {
		w.root.Remove(temp)
		return fmt.Errorf("cannot replace file: %w", err)
	}
	return nil
}

func (w *Workspace) writeNew(name, content string, mode fs.FileMode) error {
	file, err := w.root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if errors.Is(err, fs.ErrExist) {
		return errors.New("file already exists")
	}
	if err != nil {
		return fmt.Errorf("cannot create file: %w", err)
	}
	_, err = io.WriteString(file, content)
	err = errors.Join(err, file.Chmod(mode), file.Sync(), file.Close())
	if err != nil {
		w.root.Remove(name)
		return fmt.Errorf("cannot write file: %w", err)
	}
	return nil
}

func decode(args string, into any) error {
	dec := json.NewDecoder(strings.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	return nil
}

func checkText(s string) error {
	if len(s) > maxFileSize || !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
		return errors.New("content must be text of 1 MiB at most")
	}
	return nil
}

func prefixLines(prefix, text string) string {
	if text == "" {
		return ""
	}
	return prefix + strings.ReplaceAll(strings.TrimSuffix(text, "\n"), "\n", "\n"+prefix) + "\n"
}
