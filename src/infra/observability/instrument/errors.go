/*
ALGORITHM & ARCHITECTURE BLUEPRINT: OB v4.0 STACK-CAPTURING ERRORS (OB-32, OB-32a, OB-37)

 1. Role:
    - Provides NewError and FromExternal constructors that capture the call stack at origin.
    - Preserves cause chains and exposes origin function/file/line + formatted stacktrace.
 2. Invariants:
    - Wrapping an already-captured error never overwrites its origin stack.
    - Zero inline comments below this header.
*/
package instrument

import (
	"fmt"
	"runtime"
	"strings"

	"internal-developer-platform/src/infra/observability"
)

type OriginError struct {
	Type     string
	Message  string
	Cause    error
	Stack    string
	Function string
	File     string
	Line     int
}

func (e *OriginError) Error() string {
	if e.Cause != nil && e.Cause.Error() != e.Message {
		return fmt.Sprintf("%s: %s: %v", e.Type, e.Message, e.Cause)
	}
	if e.Type != "" {
		return fmt.Sprintf("%s: %s", e.Type, e.Message)
	}
	return e.Message
}

func (e *OriginError) Unwrap() error {
	return e.Cause
}

func (e *OriginError) Kind() string { return e.Type }

func (e *OriginError) Origin() (string, string, string, int) {
	return e.Stack, e.Function, e.File, e.Line
}

func captureStack(skip int) (string, string, string, int) {
	pcs := make([]uintptr, 16)
	n := runtime.Callers(skip+1, pcs)
	if n == 0 {
		return "", "", "", 0
	}
	frames := runtime.CallersFrames(pcs[:n])
	var b strings.Builder
	var topFn, topFile string
	var topLine int
	first := true
	for {
		f, more := frames.Next()
		rel := observability.RepoRelative(f.File)
		if first {
			topFn = f.Function
			topFile = rel
			topLine = f.Line
			first = false
		}
		fmt.Fprintf(&b, "%s\n\t%s:%d\n", f.Function, rel, f.Line)
		if !more {
			break
		}
	}
	return b.String(), topFn, topFile, topLine
}

func NewError(errType, message string, cause ...error) error {
	var c error
	if len(cause) > 0 {
		c = cause[0]
	}
	stack, fn, file, line := captureStack(2)
	return &OriginError{
		Type:     errType,
		Message:  message,
		Cause:    c,
		Stack:    stack,
		Function: fn,
		File:     file,
		Line:     line,
	}
}

func NewErrorSkip(skip int, errType, message string, cause ...error) error {
	var c error
	if len(cause) > 0 {
		c = cause[0]
	}
	stack, fn, file, line := captureStack(2 + skip)
	return &OriginError{Type: errType, Message: message, Cause: c, Stack: stack, Function: fn, File: file, Line: line}
}

func FromExternal(err error) error {
	if err == nil {
		return nil
	}
	if _, ok := err.(*OriginError); ok {
		return err
	}
	stack, fn, file, line := captureStack(2)
	return &OriginError{
		Type:     fmt.Sprintf("%T", err),
		Message:  err.Error(),
		Cause:    err,
		Stack:    stack,
		Function: fn,
		File:     file,
		Line:     line,
	}
}
