// Package message is the core of the domain: what a conversation is made of.
// It knows nothing about providers, tools or storage.
package message

import "strings"

type Role string

const (
	System    Role = "system"
	User      Role = "user"
	Assistant Role = "assistant"
)

// Message is one entry of a conversation.
type Message struct {
	Role  Role
	Parts []Part
}

// Part is a piece of a message. The interface is sealed: only this package can
// add a variant, so a type switch over parts can be exhaustive.
type Part interface{ isPart() }

// Text is plain text written by a human or a model.
type Text struct{ Text string }

func (Text) isPart() {}

// NewText builds a message holding a single text part.
func NewText(role Role, text string) Message {
	return Message{Role: role, Parts: []Part{Text{text}}}
}

// Text concatenates the text parts of the message.
func (m Message) Text() string {
	var b strings.Builder
	for _, p := range m.Parts {
		if t, ok := p.(Text); ok {
			b.WriteString(t.Text)
		}
	}
	return b.String()
}
