// Package agent orchestrates a conversation. It declares, in its own terms,
// what it needs from the outside world; adapters implement it.
package agent

import (
	"context"

	"github.com/grotadmorv/leto-harness/internal/message"
)

// Model is a language model that streams its answer.
//
// Stream calls emit from the calling goroutine, in order. It returns either a
// complete message or an error, never a partial message without an error.
// Cancelling ctx stops the generation.
type Model interface {
	Stream(ctx context.Context, req Request, emit func(Event)) (Completion, error)
}

type Request struct {
	Model    string
	Messages []message.Message
}

// Completion is a finished model answer.
type Completion struct {
	Message message.Message
	Finish  Finish
	Usage   Usage
}

// Finish says why the model stopped.
type Finish string

const (
	FinishStop     Finish = "stop"
	FinishLength   Finish = "length"   // output limit reached, the answer is cut
	FinishFiltered Finish = "filtered" // stopped by a safety filter
	FinishUnknown  Finish = "unknown"
)

// Usage counts tokens. Cached and CacheWrite are part of Input.
type Usage struct {
	Input, Output      int
	Cached, CacheWrite int
}

// Event is something a client may want to show while a turn is running.
type Event interface{ isEvent() }

// TextDelta is the next piece of the answer.
type TextDelta struct{ Text string }

func (TextDelta) isEvent() {}
