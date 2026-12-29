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
		h := Ask(Open(instructions), "one")
		h = Ask(Close(h, "interrupted"), "two")
		h = Close(append(h, message.NewText(message.Assistant, "done")), "unused")
		if got := roles(h); got != want {
			t.Errorf("%q: roles = %s, want %s", instructions, got, want)
		}
	}
}

func TestInstructionsComeBeforeTheQuestion(t *testing.T) {
	open := Open("use tabs")
	h := Ask(open, "hi")
	if want := "<project_instructions>\nuse tabs\n</project_instructions>\n\nhi"; h[1].Text() != want {
		t.Errorf("got %q", h[1].Text())
	}
	if len(open[1].Parts) != 1 {
		t.Error("the opening was changed")
	}
}
