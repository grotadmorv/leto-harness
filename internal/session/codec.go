package session

import (
	"fmt"

	"github.com/grotadmorv/leto-harness/internal/message"
)

const (
	kindStart      = "start"
	kindTurn       = "turn"
	kindCompaction = "compaction"
	version        = 1
)

type record struct {
	Kind      string          `json:"kind"`
	Time      string          `json:"time"`
	Version   int             `json:"version,omitempty"`
	ID        string          `json:"id,omitempty"`
	Workspace string          `json:"workspace,omitempty"`
	Messages  []recordMessage `json:"messages,omitempty"`
}

type recordMessage struct {
	Role  message.Role `json:"role"`
	Parts []recordPart `json:"parts"`
}

type recordPart struct {
	Kind    string          `json:"kind"`
	ID      string          `json:"id,omitempty"`
	Name    string          `json:"name,omitempty"`
	Outcome message.Outcome `json:"outcome,omitempty"`
	Text    string          `json:"text"`
}

func encode(messages []message.Message) ([]recordMessage, error) {
	var out []recordMessage
	for _, m := range messages {
		r := recordMessage{Role: m.Role}
		for _, p := range m.Parts {
			switch p := p.(type) {
			case message.Text:
				r.Parts = append(r.Parts, recordPart{Kind: "text", Text: p.Text})
			case message.ToolCall:
				r.Parts = append(r.Parts, recordPart{Kind: "call", ID: p.ID, Name: p.Name, Text: p.Args})
			case message.ToolResult:
				r.Parts = append(r.Parts, recordPart{Kind: "result", ID: p.CallID, Outcome: p.Outcome, Text: p.Content})
			default:
				return nil, fmt.Errorf("session: cannot save %T", p)
			}
		}
		out = append(out, r)
	}
	return out, nil
}

func decode(messages []recordMessage) ([]message.Message, error) {
	var out []message.Message
	for _, r := range messages {
		m := message.Message{Role: r.Role}
		for _, p := range r.Parts {
			switch p.Kind {
			case "text":
				m.Parts = append(m.Parts, message.Text{Text: p.Text})
			case "call":
				m.Parts = append(m.Parts, message.ToolCall{ID: p.ID, Name: p.Name, Args: p.Text})
			case "result":
				m.Parts = append(m.Parts, message.ToolResult{CallID: p.ID, Outcome: p.Outcome, Content: p.Text})
			default:
				return nil, fmt.Errorf("session: unknown part %q", p.Kind)
			}
		}
		out = append(out, m)
	}
	return out, nil
}
