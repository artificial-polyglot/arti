package logger

import (
	"strings"
)

// Status is an error returned by Arti's functions. Message says what failed, Status is its code
// in the style of HTTP, Err is the underlying error, Request is the request of the run, and Trace
// is the Arti source lines that led to it.
type Status struct {
	Message string `json:"message"`
	Status  int    `json:"status"`
	Err     string `json:"error,omitempty"`
	Request string `json:"request"`
	Trace   string `json:"trace,omitempty"`
}

// Error returns the same text as String, so that a Status is a Go error.
func (e *Status) Error() string {
	return e.String()
}

// String returns the message, the error and the trace, one to a line. It does not use package fmt,
// which caused a stack overflow here.
func (e *Status) String() string {
	var result = make([]string, 0)
	result = append(result, "Message: "+e.Message)
	result = append(result, "Error: "+e.Err)
	if e.Trace != "" {
		result = append(result, "Trace: "+e.Trace)
	}
	return strings.Join(result, "\n")
}
