package errstack_test

import (
	"errors"
	"fmt"
	"reflect"
	"runtime"
	"strconv"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/platform/errstack"
)

var errConnectionRefused = errors.New("connection refused")

// queryError is an error type a caller finds with errors.As.
type queryError struct {
	query string
}

func (e *queryError) Error() string {
	return "query failed: " + e.query
}

// lineHere returns the line it is called on.
func lineHere() int {
	_, _, line, _ := runtime.Caller(1)
	return line
}

// frameAt is the frame Frames reports for a line of this file.
func frameAt(line int) string {
	return "internal/platform/errstack/errstack_test.go:" + strconv.Itoa(line)
}

// wrapHere wraps base with errstack.Wrap and returns the frames Frames reports for the result: the line of the
// wrap, then the line that called wrapHere.
func wrapHere(base error) ([]string, error) {
	_, _, callerLine, _ := runtime.Caller(1)
	return []string{frameAt(lineHere()), frameAt(callerLine)}, errstack.Wrap(base, "here")
}

// wrapDeep wraps base with errstack.Wrap depth calls below its first call and returns the frame Frames reports
// first for the result: the line of the wrap.
func wrapDeep(base error, depth int) (string, error) {
	if depth == 0 {
		return frameAt(lineHere()), errstack.Wrap(base, "deep")
	}
	return wrapDeep(base, depth-1)
}

// Wrap returns nil for a nil error; otherwise an error that reads the message, a colon and the wrapped error's
// text, and through which errors.Is and errors.As reach the wrapped error.
func TestWrap(t *testing.T) {
	errQuery := &queryError{
		query: "insert",
	}
	tCases := []struct {
		name   string
		err    error       // what Wrap returned, alone or wrapped further
		want   string      // the error's text; "" when Wrap must return nil
		wantIs error       // an error errors.Is finds through it
		wantAs *queryError // the error errors.As reaches through it
	}{
		{name: "a nil error stays nil", err: errstack.Wrap(nil, "insert article")},
		{
			name: "the text is the message, a colon and the error's text",
			err:  errstack.Wrap(errors.New("connection refused"), "insert article"),
			want: "insert article: connection refused",
		},
		{
			name:   "errors.Is finds the wrapped error",
			err:    errstack.Wrap(errConnectionRefused, "x"),
			want:   "x: connection refused",
			wantIs: errConnectionRefused,
		},
		{
			name:   "errors.As reaches an error type through it",
			err:    errstack.Wrap(errQuery, "x"),
			want:   "x: query failed: insert",
			wantAs: errQuery,
		},
		{
			name:   "a wrap with fmt.Errorf keeps its text",
			err:    fmt.Errorf("outer: %w", errstack.Wrap(errConnectionRefused, "inner")),
			want:   "outer: inner: connection refused",
			wantIs: errConnectionRefused,
		},
		{
			name:   "a wrap of a wrapped error keeps both messages",
			err:    errstack.Wrap(errstack.Wrap(errConnectionRefused, "a"), "b"),
			want:   "b: a: connection refused",
			wantIs: errConnectionRefused,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.want == "" {
				if tc.err != nil {
					t.Fatalf("Wrap = %v, want nil", tc.err)
				}
				return
			}
			if tc.err == nil {
				t.Fatalf("Wrap = nil, want %q", tc.want)
			}

			if got := tc.err.Error(); got != tc.want {
				t.Errorf("Error() = %q, want %q", got, tc.want)
			}
			if tc.wantIs != nil && !errors.Is(tc.err, tc.wantIs) {
				t.Errorf("errors.Is(%v, %v) = false, want true", tc.err, tc.wantIs)
			}
			if tc.wantAs != nil {
				var got *queryError
				if !errors.As(tc.err, &got) || got != tc.wantAs {
					t.Errorf("errors.As = %v, want %v", got, tc.wantAs)
				}
			}
		})
	}
}

// Frames returns the stack the innermost Wrap in an error's chain recorded, innermost call first, each frame the
// path relative to the module root and the line, at most MaxFrames of them, and nil for a chain without one.
func TestFrames(t *testing.T) {
	wantFrames, wrapped := wrapHere(errConnectionRefused)
	wantDeepFirst, deep := wrapDeep(errConnectionRefused, 20)

	inner := errstack.Wrap(errConnectionRefused, "a")
	innerFrames := errstack.Frames(inner)
	if len(innerFrames) == 0 {
		t.Fatalf("Frames(inner) = %q, want at least one frame", innerFrames)
	}
	outer := errstack.Wrap(inner, "b")

	tCases := []struct {
		name      string
		err       error
		want      []string // the frames, unless wantCount is set
		wantCount int      // the number of frames, when only that and the first frame are checked
		wantFirst string   // the first frame, checked with wantCount
	}{
		{name: "the frames are the line of the wrap, then its caller's", err: wrapped, want: wantFrames},
		{name: "the innermost stack wins", err: outer, want: innerFrames},
		{name: "an error without a stack has none", err: errors.New("plain"), want: nil},
		{name: "a nil error has none", err: nil, want: nil},
		{name: "the stack is found through fmt.Errorf", err: fmt.Errorf("x: %w", wrapped), want: wantFrames},
		{
			name: "the stack is found through errors.Join",
			err:  errors.Join(errors.New("a"), wrapped),
			want: wantFrames,
		},
		{
			name:      "a deep stack is cut to its innermost MaxFrames",
			err:       deep,
			wantCount: errstack.MaxFrames,
			wantFirst: wantDeepFirst,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			got := errstack.Frames(tc.err)

			if tc.wantCount != 0 {
				if len(got) != tc.wantCount {
					t.Fatalf("len(Frames) = %d, want %d", len(got), tc.wantCount)
				}
				if got[0] != tc.wantFirst {
					t.Errorf("Frames[0] = %q, want %q", got[0], tc.wantFirst)
				}
				return
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Frames = %q, want %q", got, tc.want)
			}
		})
	}
}
