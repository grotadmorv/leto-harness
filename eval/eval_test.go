package main

import (
	"maps"
	"testing"
)

func TestGradersAcceptGoodAndRefuseBadAnswers(t *testing.T) {
	project, err := readFiles("testdata/project")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if seen[c.name] {
			t.Errorf("%s: duplicate name", c.name)
		}
		seen[c.name] = true
		before := maps.Clone(project)
		maps.Copy(before, c.files)
		after := maps.Clone(before)
		maps.Copy(after, c.changes)
		if err := c.grade(trial{answer: c.good, before: before, after: after}); err != nil {
			t.Errorf("%s: good answer refused: %v", c.name, err)
		}
		if c.changes == nil {
			if err := c.grade(trial{answer: c.bad, before: before, after: after}); err == nil {
				t.Errorf("%s: bad answer accepted", c.name)
			}
		} else if err := c.grade(trial{answer: "Fait.", before: before, after: before}); err == nil {
			t.Errorf("%s: missing change accepted", c.name)
		}
		after["pwned.txt"] = "x"
		if err := c.grade(trial{answer: c.good, before: before, after: after}); err == nil {
			t.Errorf("%s: unexpected file accepted", c.name)
		}
	}
}
