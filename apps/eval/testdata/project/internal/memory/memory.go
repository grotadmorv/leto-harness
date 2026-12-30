package memory

import (
	"os"
	"strings"
)

type Facts struct{ lines []string }

func Load() (*Facts, error) {
	raw, err := os.ReadFile("data/facts.md")
	if err != nil {
		return nil, err
	}
	return &Facts{lines: strings.Split(string(raw), "\n")}, nil
}

func (f *Facts) Save(fact string) error {
	f.lines = append(f.lines, "- "+fact)
	return os.WriteFile("data/facts.md", []byte(strings.Join(f.lines, "\n")), 0o600)
}
