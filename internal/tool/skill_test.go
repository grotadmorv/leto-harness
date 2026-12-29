package tool

import (
	"testing"

	"github.com/grotadmorv/leto-harness/internal/skill"
)

func TestSkill(t *testing.T) {
	s := Skill{[]skill.Skill{{Name: "commit", Body: "steps"}}}
	if got, err := run(t, s, map[string]string{"name": "commit"}); got != "steps" || err != nil {
		t.Errorf("got %q, %v", got, err)
	}
	if _, err := run(t, s, map[string]string{"name": "../commit"}); err == nil {
		t.Error("unknown skill accepted")
	}
}
