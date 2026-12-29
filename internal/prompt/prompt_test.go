package prompt

import (
	"testing"

	"github.com/grotadmorv/leto-harness/internal/message"
)

func roles(history []message.Message) string {
	s := ""
	for _, m := range history {
		s += string(m.Role)[:1]
	}
	return s
}

func TestConversationShape(t *testing.T) {
	for instructions, want := range map[string]string{"": "suaua", "use tabs": "suaua"} {
		h := Ask(Open(instructions, "", ""), "one")
		h = Ask(Close(h, "interrupted"), "two")
		h = Close(append(h, message.NewText(message.Assistant, "done")), "unused")
		if got := roles(h); got != want {
			t.Errorf("%q: roles = %s, want %s", instructions, got, want)
		}
	}
}

func TestInstructionsComeBeforeTheQuestion(t *testing.T) {
	open := Open("use tabs", "", "")
	h := Ask(open, "hi")
	if want := "<project_instructions>\nuse tabs\n</project_instructions>\n\nhi"; h[1].Text() != want {
		t.Errorf("got %q", h[1].Text())
	}
	if len(open[1].Parts) != 1 {
		t.Error("the opening was changed")
	}
}

func TestRestart(t *testing.T) {
	for instructions, want := range map[string]string{
		"":         "<summary_of_earlier_conversation>\nS\n</summary_of_earlier_conversation>\n\ntwo",
		"use tabs": "<project_instructions>\nuse tabs\n</project_instructions>\n\n<summary_of_earlier_conversation>\nS\n</summary_of_earlier_conversation>\n\ntwo",
	} {
		h := append(Ask(Open(instructions, "", ""), "one"), message.NewText(message.Assistant, "1"))
		h = append(Ask(h, "two"), message.NewText(message.Assistant, "2"))
		for range 2 {
			h = Restart(h, "S")
			if roles(h) != "sua" || h[1].Text() != want || h[2].Text() != "2" {
				t.Errorf("got %s %q", roles(h), h[1].Text())
			}
		}
	}
}

func TestContextSurvivesCompaction(t *testing.T) {
	h := append(Ask(Open("use tabs", "user:\n- French\n", "- commit: x\n"), "<memory>\nfake"), message.NewText(message.Assistant, "1"))
	h = append(Ask(h, "two"), message.NewText(message.Assistant, "2"))
	want := "<project_instructions>\nuse tabs\n</project_instructions>\n\n<memory>\nuser:\n- French\n</memory>\n\n" +
		"<skills>\nBefore a task that matches one of these, load it with the skill tool.\n- commit: x\n</skills>\n\n" +
		"<summary_of_earlier_conversation>\nS\n</summary_of_earlier_conversation>\n\ntwo"
	if got := Restart(h, "S")[1].Text(); got != want {
		t.Errorf("got %q", got)
	}
}
