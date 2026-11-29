package i18n

import (
	"encoding/json"
	"errors"
)

// Code names an error the webview writes in its language, as the message error.<code> (rule L-9). The codes are
// generated from the catalogs' error.* keys (codes_gen.go, scripts/i18n_gen.py).
type Code string

// Error is an error that reaches the webview: a code and its string arguments, never a text. The cause, if any,
// stays on the Go side (logs).
type Error struct {
	Code Code
	Args map[string]string
	Err  error
}

// Coded returns an [*Error] of code wrapping err (which may be nil): err stays on the Go side.
func Coded(code Code, err error) *Error { return &Error{Code: code, Err: err} }

func (e *Error) Error() string {
	if e.Err != nil {
		return string(e.Code) + ": " + e.Err.Error()
	}
	return string(e.Code)
}

func (e *Error) Unwrap() error { return e.Err }

// cause is what the webview receives as a Wails CallError's cause.
type cause struct {
	Code Code              `json:"code"`
	Args map[string]string `json:"args,omitempty"`
}

// MarshalError is the application's Wails MarshalError (rule L-9): an [*Error] anywhere in err's chain is sent as
// its code and arguments; any other error as [CodeInternal]. Wails also puts err.Error() in the CallError's message:
// app.QuietCallErrors empties it before the answer leaves Go, so no Go text reaches the webview.
func MarshalError(err error) []byte {
	c := cause{Code: CodeInternal}
	if e, ok := errors.AsType[*Error](err); ok {
		c = cause{Code: e.Code, Args: e.Args}
	}
	b, _ := json.Marshal(c) // a string code and string arguments always marshal
	return b
}
