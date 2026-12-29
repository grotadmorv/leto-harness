package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/grotadmorv/leto-harness/internal/agent"
	"github.com/grotadmorv/leto-harness/internal/policy"
)

const (
	maxFileSize  = 1 << 20
	maxReadLines = 200
	maxReadBytes = 8 << 10
)

type ReadFile struct {
	dir  string
	root *os.Root
}

var _ agent.Tool = (*ReadFile)(nil)

func NewReadFile(dir string) (*ReadFile, error) {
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
	return &ReadFile{dir: real, root: root}, nil
}

func (*ReadFile) Spec() agent.ToolSpec {
	return agent.ToolSpec{
		Name:        "read_file",
		Description: "Read a workspace text file, 200 lines at most. The first line gives the range and total.",
		Schema:      json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"},"start":{"type":"integer","description":"first line, default 1"}},"required":["path"]}`),
	}
}

func (f *ReadFile) Plan(args string) (agent.Operation, error) {
	in := struct {
		Path  string `json:"path"`
		Start int    `json:"start"`
	}{Start: 1}
	dec := json.NewDecoder(strings.NewReader(args))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		return agent.Operation{}, fmt.Errorf("invalid arguments: %w", err)
	}
	if in.Path == "" || in.Start < 1 {
		return agent.Operation{}, errors.New("invalid arguments: path is required and start must be at least 1")
	}
	name, err := f.resolve(in.Path)
	if err != nil {
		return agent.Operation{}, err
	}
	return agent.Operation{
		Access: policy.Request{Action: policy.ReadFile, Resource: filepath.ToSlash(name)},
		Run:    func(context.Context) (string, error) { return f.read(name, in.Start) },
	}, nil
}

func (f *ReadFile) resolve(name string) (string, error) {
	if !filepath.IsAbs(name) {
		name = filepath.Join(f.dir, name)
	}
	outside := errors.New("path is outside the workspace")
	if rel, err := filepath.Rel(f.dir, name); err != nil || !filepath.IsLocal(rel) {
		return "", outside
	}
	real, err := filepath.EvalSymlinks(name)
	if err != nil {
		return "", errors.New("file not found")
	}
	rel, err := filepath.Rel(f.dir, real)
	if err != nil || !filepath.IsLocal(rel) {
		return "", outside
	}
	return rel, nil
}

func (f *ReadFile) read(name string, start int) (string, error) {
	info, err := f.root.Lstat(name)
	if err != nil {
		return "", errors.New("file not found")
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("not a regular file")
	}
	file, err := f.root.Open(name)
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
	return window(string(data), start)
}

func window(text string, start int) (string, error) {
	lines := strings.SplitAfter(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return "empty file", nil
	}
	if start > len(lines) {
		return "", fmt.Errorf("start is past the end: the file has %d lines", len(lines))
	}
	var b strings.Builder
	end := start - 1
	for end < len(lines) && end < start-1+maxReadLines && b.Len()+len(lines[end]) <= maxReadBytes {
		b.WriteString(lines[end])
		end++
	}
	if end == start-1 {
		return "", fmt.Errorf("line %d is longer than %d bytes", start, maxReadBytes)
	}
	return fmt.Sprintf("lines %d-%d of %d\n%s", start, end, len(lines), b.String()), nil
}
