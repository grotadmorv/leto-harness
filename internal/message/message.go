package message

import "strings"

type Role string

const (
	System    Role = "system"
	User      Role = "user"
	Assistant Role = "assistant"
)

type Message struct {
	Role  Role
	Parts []Part
}

type Part interface{ isPart() }

type Text struct{ Text string }

func (Text) isPart() {}

func NewText(role Role, text string) Message {
	return Message{Role: role, Parts: []Part{Text{text}}}
}

func (m Message) Text() string {
	var b strings.Builder
	for _, p := range m.Parts {
		if t, ok := p.(Text); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}
