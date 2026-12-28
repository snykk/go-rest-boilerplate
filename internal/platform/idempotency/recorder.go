package idempotency

import (
	"bytes"
	"net/http"
)

// recorder passes a response on to the client as it is written, and keeps its status and a copy of its body up
// to limit bytes.
type recorder struct {
	http.ResponseWriter
	limit    int
	status   int
	body     bytes.Buffer
	overflow bool
}

// newRecorder returns a recorder that writes to w and copies at most limit bytes of the body.
func newRecorder(w http.ResponseWriter, limit int) *recorder {
	return &recorder{
		ResponseWriter: w,
		limit:          limit,
	}
}

// WriteHeader keeps the first final status, 200 or over, and passes status on.
func (r *recorder) WriteHeader(status int) {
	if r.status == 0 && status >= http.StatusOK {
		r.status = status
	}
	r.ResponseWriter.WriteHeader(status)
}

// Write copies data, unless the body grows past the limit, and passes it on.
func (r *recorder) Write(data []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	r.keep(data)
	return r.ResponseWriter.Write(data)
}

// Unwrap lets http.ResponseController reach the underlying writer.
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// keep adds data to the copy of the body. Once the body is over the limit it drops the copy and keeps nothing more.
func (r *recorder) keep(data []byte) {
	if r.overflow {
		return
	}
	if r.body.Len()+len(data) > r.limit {
		r.overflow = true
		r.body = bytes.Buffer{}
		return
	}
	r.body.Write(data)
}

// result returns the status the client got: 200 when the handler wrote nothing.
func (r *recorder) result() int {
	if r.status == 0 {
		return http.StatusOK
	}
	return r.status
}
