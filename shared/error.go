package shared

import (
	"fmt"
	"strings"
)

// ErrorFields selects the fields populated in validation errors.
type ErrorFields uint8

const (
	ErrorMessage ErrorFields = 1 << iota
	ErrorLocation
	ErrorValue
	ErrorCode
	ErrorParams
)

const (
	TypedErrorFields      = ErrorMessage | ErrorLocation | ErrorValue | ErrorCode
	PlainErrorFields      = ErrorMessage | ErrorLocation
	StructuredErrorFields = ErrorLocation | ErrorValue | ErrorCode | ErrorParams
	AllErrorFields        = TypedErrorFields | ErrorParams
)

// Error define a custom error struct.
type Error struct {
	// A human-readable error message.
	Message string
	// The location where the error occurred (e.g., file and line number).
	Location string
	// Additional error information (e.g., a value that caused the error).
	Value any
	// Code is the stable code of the rule, e.g. string.max_len, for the clients that translate the messages themselves.
	Code string `json:",omitempty"`
	// Params are the named parameters of the message, e.g. {"max": 64}, they are shared by the errors of the rule.
	Params map[string]any `json:",omitempty"`
}

// Error implements the error interface by defining an Error() method.
func (e Error) Error() string {
	message := e.Message
	if message == "" {
		message = e.Code
	}
	if e.Location == "" && e.Value == nil {
		return message
	}
	if e.Value == nil {
		return fmt.Sprintf("%s (%s)", message, e.Location)
	}
	return fmt.Sprintf("%s (%s: %v)", message, e.Location, e.Value)
}

// Errors is the errors of a validation as one error, e.g. for the validator interfaces of the frameworks.
// Get it back from an error by errors.As(err, &errs).
type Errors []Error

// Error returns the errors joined by "; ".
func (e Errors) Error() string {
	var b strings.Builder
	for i, err := range e {
		if i > 0 {
			b.WriteString("; ")
		}
		b.WriteString(err.Error())
	}
	return b.String()
}
