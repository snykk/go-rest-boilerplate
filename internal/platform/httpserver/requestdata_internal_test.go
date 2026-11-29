package httpserver

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// capture.Read copies and counts what is read through it. Before the bytes arrive it makes room for at most 64
// KiB of the declared Content-Length, so a client that claims more than the body limit, or sends less than it
// claims, gets no larger copy, and makes none for a body of unknown length; past that the copy grows only with
// the bytes read.
func TestCaptureRead(t *testing.T) {
	tCases := []struct {
		name       string
		length     int64 // the declared Content-Length; -1 means unknown
		sent       int   // the bytes the client sends
		bodyLimit  int64 // the limit of a BodyLimit over the capture; 0 means none
		wantRead   int64
		wantMaxCap int // the most room the copy may hold; 0 means not checked
	}{
		{
			name:       "a length claimed over the body limit reserves at most 64 KiB",
			length:     1 << 30,
			sent:       1000,
			bodyLimit:  64,
			wantRead:   65,
			wantMaxCap: 64 << 10,
		},
		{
			name:       "a client sending less than it claims gets at most 64 KiB",
			length:     1 << 20,
			sent:       1,
			wantRead:   1,
			wantMaxCap: 64 << 10,
		},
		{
			name:       "a body of unknown length reserves nothing ahead",
			length:     -1,
			sent:       100,
			wantRead:   100,
			wantMaxCap: 1<<10 - 1,
		},
		{
			name:     "a body over 64 KiB is copied whole as it is read",
			length:   200 << 10,
			sent:     200 << 10,
			wantRead: 200 << 10,
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			body := &capture{
				body:   io.NopCloser(strings.NewReader(strings.Repeat("x", tc.sent))),
				length: tc.length,
			}
			var reader io.Reader = body
			if tc.bodyLimit != 0 {
				reader = http.MaxBytesReader(httptest.NewRecorder(), body, tc.bodyLimit)
			}

			_, _ = io.Copy(io.Discard, reader)

			if body.read != tc.wantRead {
				t.Errorf("read = %d, want %d", body.read, tc.wantRead)
			}
			if int64(body.copied.Len()) != tc.wantRead {
				t.Errorf("copied = %d bytes, want %d", body.copied.Len(), tc.wantRead)
			}
			if tc.wantMaxCap != 0 && body.copied.Cap() > tc.wantMaxCap {
				t.Errorf("copy's room = %d bytes, want at most %d", body.copied.Cap(), tc.wantMaxCap)
			}
		})
	}
}
