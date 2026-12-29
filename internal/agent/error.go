package agent

import "fmt"

// ModelError is a failure reported by a model provider, in terms the agent can
// act on whatever the provider is.
type ModelError struct {
	Kind    ErrorKind
	Message string
}

func (e *ModelError) Error() string {
	return fmt.Sprintf("model: %s: %s", e.Kind, e.Message)
}

type ErrorKind string

const (
	ErrAuth        ErrorKind = "not authorized"
	ErrCredit      ErrorKind = "out of credit"
	ErrRateLimited ErrorKind = "rate limited"
	ErrInvalid     ErrorKind = "invalid request"
	ErrUnavailable ErrorKind = "provider unavailable"
)
