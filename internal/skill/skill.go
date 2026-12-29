package skill

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	maxFile        = 16 << 10
	maxName        = 64
	maxDescription = 160
	maxIndex       = 2 << 10
)

var validName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type Skill struct{ Name, Description, Body string }

func Load(dir string) ([]Skill, []error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, []error{err}
	}
	var skills []Skill
	var problems []error
	for _, entry := range entries {
		file := filepath.Join(dir, entry.Name(), "SKILL.md")
		info, err := os.Stat(file)
		if err != nil {
			continue
		}
		s, err := read(file, info, entry.Name())
		if err != nil {
			problems = append(problems, fmt.Errorf("skill %s skipped: %w", entry.Name(), err))
			continue
		}
		skills = append(skills, s)
	}
	return skills, problems
}

func read(file string, info fs.FileInfo, dir string) (Skill, error) {
	if !info.Mode().IsRegular() || info.Size() > maxFile {
		return Skill{}, errors.New("SKILL.md must be a file of 16 KiB at most")
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return Skill{}, err
	}
	if !utf8.Valid(raw) {
		return Skill{}, errors.New("SKILL.md is not a text file")
	}
	fields, body, err := parse(string(raw))
	if err != nil {
		return Skill{}, err
	}
	s := Skill{Name: fields["name"], Description: fields["description"], Body: body}
	switch {
	case s.Name != dir || len(s.Name) > maxName || !validName.MatchString(s.Name):
		return Skill{}, fmt.Errorf("name %q must match its folder and use a-z, 0-9 and single hyphens", s.Name)
	case s.Description == "":
		return Skill{}, errors.New("description is missing")
	case s.Body == "":
		return Skill{}, errors.New("instructions are missing")
	}
	return s, nil
}

func parse(text string) (map[string]string, string, error) {
	text = strings.ReplaceAll(strings.TrimPrefix(text, "\ufeff"), "\r\n", "\n")
	text, opened := strings.CutPrefix(text, "---\n")
	header, body, closed := strings.Cut(text, "\n---\n")
	if !opened || !closed {
		return nil, "", errors.New("the header between --- lines is missing")
	}
	fields := map[string]string{}
	key := ""
	for line := range strings.SplitSeq(header, "\n") {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			fields[key] = strings.TrimSpace(fields[key] + " " + strings.TrimSpace(line))
			continue
		}
		name, value, ok := strings.Cut(line, ":")
		if !ok || strings.HasPrefix(line, "#") {
			key = ""
			continue
		}
		key = strings.TrimSpace(name)
		value = strings.TrimSpace(value)
		if slices.Contains([]string{">", "|", ">-", "|-"}, value) {
			value = ""
		}
		fields[key] = value
	}
	for k, v := range fields {
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			fields[k] = v[1 : len(v)-1]
		}
	}
	return fields, strings.TrimSpace(body), nil
}

func Index(skills []Skill) string {
	var b strings.Builder
	for _, s := range skills {
		description := []rune(s.Description)
		if len(description) > maxDescription {
			description = append(description[:maxDescription], '…')
		}
		line := "- " + s.Name + ": " + string(description) + "\n"
		if b.Len()+len(line) > maxIndex {
			line = "- " + s.Name + "\n"
		}
		b.WriteString(line)
	}
	return b.String()
}
