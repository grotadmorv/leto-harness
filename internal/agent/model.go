package agent

import (
	"context"
	"encoding/json"

	"github.com/grotadmorv/leto-harness/internal/message"
)

type Model interface {
	Stream(ctx context.Context, req Request, emit func(Event)) (Completion, error)
}

type Request struct {
	Session   string
	Model     string
	Messages  []message.Message
	Tools     []ToolSpec
	MaxTokens int
}

type ToolSpec struct {
	Name        string
	Description string
	Schema      json.RawMessage
	Parallel    bool
}

type Completion struct {
	Message message.Message
	Finish  Finish
	Usage   Usage
}

type Finish string

const (
	FinishStop     Finish = "stop"
	FinishLength   Finish = "length"
	FinishFiltered Finish = "filtered"
	FinishTools    Finish = "tools"
	FinishUnknown  Finish = "unknown"
)

type Usage struct {
	Input, Output      int
	Cached, CacheWrite int
	Cost               float64
}

func (u Usage) Total() int { return u.Input + u.Output }

func (u Usage) Fresh() int { return u.Total() - u.Cached }

func (u Usage) Add(v Usage) Usage {
	return Usage{
		Input:      u.Input + v.Input,
		Output:     u.Output + v.Output,
		Cached:     u.Cached + v.Cached,
		CacheWrite: u.CacheWrite + v.CacheWrite,
		Cost:       u.Cost + v.Cost,
	}
}

type Event interface{ isEvent() }

type TextDelta struct{ Text string }

func (TextDelta) isEvent() {}

type ToolStarted struct{ Call message.ToolCall }

func (ToolStarted) isEvent() {}

type ToolFinished struct {
	Call   message.ToolCall
	Result message.ToolResult
}

func (ToolFinished) isEvent() {}
