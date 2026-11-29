// Package errstack records where an error was first wrapped, so a log can show the code path that met it.
package errstack

import (
	"errors"
	"fmt"
	"runtime"
	"strconv"
	"strings"
	"sync"
)

// MaxFrames is the most frames Frames returns.
const MaxFrames = 10

// recordedCalls is how many calls Wrap records, before Frames drops those outside the module.
const recordedCalls = 64

type stackError struct {
	message string
	err     error
	stack   []uintptr
}

func (e *stackError) Error() string {
	return e.message + ": " + e.err.Error()
}

func (e *stackError) Unwrap() error {
	return e.err
}

// Wrap returns nil for a nil err. Otherwise it returns an error whose Error is message + ": " + err.Error() and
// which unwraps to err. The error records the stack of Wrap's caller unless err's chain already carries a stack
// recorded by Wrap, so the first wrap of an error keeps the stack Frames reports.
func Wrap(err error, message string) error {
	if err == nil {
		return nil
	}

	if _, recorded := errors.AsType[*stackError](err); recorded {
		return fmt.Errorf("%s: %w", message, err)
	}

	stack := make([]uintptr, recordedCalls)
	n := runtime.Callers(2, stack)
	return &stackError{
		message: message,
		err:     err,
		stack:   stack[:n],
	}
}

// Frames returns the stack Wrap recorded in err's chain: the first one found walking the chain through
// Unwrap() error and, depth first, Unwrap() []error. Its frames come innermost call first, each written
// path:line with the path relative to the module root, as the logger writes source, also in a binary built with
// -trimpath. Frames keeps only the module's own frames outside the HTTP middleware, internal/platform/httpserver
// and internal/platform/auth, at most MaxFrames of them. It returns nil when the chain carries no stack, or when
// none of the stack's frames is kept.
func Frames(err error) []string {
	recorded, ok := errors.AsType[*stackError](err)
	if !ok {
		return nil
	}

	var frames []string
	callers := runtime.CallersFrames(recorded.stack)
	for len(frames) < MaxFrames {
		frame, more := callers.Next()
		if path, kept := modulePath(frame.File); kept {
			frames = append(frames, path+":"+strconv.Itoa(frame.Line))
		}
		if !more {
			break
		}
	}
	return frames
}

// modulePath returns file relative to the module root, and false for a file outside the module or inside
// internal/platform/httpserver or internal/platform/auth.
func modulePath(file string) (string, bool) {
	path, inModule := strings.CutPrefix(file, moduleRoot())
	if !inModule || strings.HasPrefix(path, "internal/platform/httpserver/") ||
		strings.HasPrefix(path, "internal/platform/auth/") {
		return "", false
	}
	return path, true
}

// moduleRoot is the path prefix of the module's files as the binary records them: a directory, or the module
// path when the binary is built with -trimpath.
var moduleRoot = sync.OnceValue(func() string {
	_, file, _, _ := runtime.Caller(0)
	return strings.TrimSuffix(file, "internal/platform/errstack/errstack.go")
})
