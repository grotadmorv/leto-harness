package agent

import "fmt"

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
