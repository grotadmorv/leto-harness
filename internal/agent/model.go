package agent

import (
	"context"

	"github.com/grotadmorv/leto-harness/internal/message"
)

type Model interface {
	Stream(ctx context.Context, req Request, emit func(Event)) (Completion, error)
}

type Request struct {
	Model    string
	Messages []message.Message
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
	FinishUnknown  Finish = "unknown"
)

type Usage struct {
	Input, Output      int
	Cached, CacheWrite int
}

type Event interface{ isEvent() }

type TextDelta struct{ Text string }

func (TextDelta) isEvent() {}
