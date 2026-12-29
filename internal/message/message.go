package message

import "strings"

type Role string

const (
	System    Role = "system"
	User      Role = "user"
	Assistant Role = "assistant"
	Tool      Role = "tool"
)

type Message struct {
	Role  Role
	Parts []Part
}

type Part interface{ isPart() }

type Text struct{ Text string }

func (Text) isPart() {}

type ToolCall struct {
	ID, Name string
	Args     string
}

func (ToolCall) isPart() {}

type ToolResult struct {
	CallID  string
	Outcome Outcome
	Content string
}

func (ToolResult) isPart() {}

type Outcome string

const (
	OK     Outcome = "ok"
	Failed Outcome = "failed"
	Denied Outcome = "denied"
)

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

func (m Message) ToolCalls() []ToolCall {
	var calls []ToolCall
	for _, p := range m.Parts {
		if c, ok := p.(ToolCall); ok {
			calls = append(calls, c)
		}
	}
	return calls
}
