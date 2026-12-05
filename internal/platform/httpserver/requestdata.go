package httpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/snykk/go-rest-boilerplate/internal/platform/logger"
)

// maxCaptureBytes is the most bytes of a request body AccessLog copies.
const maxCaptureBytes = 1 << 20

// maxMediaTypeBytes is the longest media type a marker names.
const maxMediaTypeBytes = 255

// maxPresizeBytes is the most room the copy of a body makes for its declared length before the bytes arrive.
const maxPresizeBytes = 64 << 10

// RequestData configures the group request AccessLog writes into an access record: query, the request's query,
// and body, the body its handler read, each present only when not empty, and the group only when one is.
//
// The query is a JSON object of the parameters url.ParseQuery finds, a parameter with one value as a string and
// with several as an array; a query that does not parse is the marker [query, <n> bytes], n its length. The body
// is empty when the handler read nothing. When the handler read the whole body, to its end or to its
// Content-Length and up to 1 MiB, and json.Valid accepts it, whatever its Content-Type, the body is written as
// sent without the whitespace between its tokens: keys in their order, a key sent twice written twice, strings
// with their escapes and numbers as written. Any other body is the marker [<media type>, <n> bytes], with the
// media type of the Content-Type, or unknown when it is absent, does not parse or is longer than 255 bytes, and
// n the bytes read.
//
// In a query or a body, the value of every secret key, at any depth and inside arrays too, is written as
// logger.Redacted. A key is secret, matched unescaped, when logger.SecretKey reports it with its characters
// case-folded as encoding/json folds a key to match a field, or when it is one of RedactKeys. A query or body
// longer than MaxBytes after its redaction is cut on a UTF-8 boundary at MaxBytes bytes, and …[truncated, <n>
// bytes] appended, n its full length. Redacting a body holds, besides the copy, at most MaxBytes bytes of it and
// a stack as deep as its nesting.
type RequestData struct {
	// MaxBytes is the longest query or body, after redaction, a record keeps; 0 keeps none, and AccessLog then
	// leaves the request body as it is.
	MaxBytes int64
	// RedactKeys are key names, matched whole and in any case, whose values are redacted at any depth of a query
	// or a body, besides the keys logger.SecretKey reports.
	RedactKeys []string
}

// attr returns the group request for r, whose body was read through body, and false when it has no member.
func (d RequestData) attr(r *http.Request, body *capture) (slog.Attr, bool) {
	if d.MaxBytes <= 0 {
		return slog.Attr{}, false
	}

	var members []slog.Attr
	if query := d.query(r.URL.RawQuery); query != "" {
		members = append(members, slog.String("query", query))
	}
	if read := d.body(r.Header.Get("Content-Type"), body); read != "" {
		members = append(members, slog.String("body", read))
	}
	if len(members) == 0 {
		return slog.Attr{}, false
	}
	return slog.GroupAttrs("request", members...), true
}

// query returns rawQuery as the member query; "" when rawQuery is empty.
func (d RequestData) query(rawQuery string) string {
	if rawQuery == "" {
		return ""
	}
	values, err := url.ParseQuery(rawQuery)
	if err != nil {
		return marker("query", int64(len(rawQuery)))
	}

	params := make(map[string]any, len(values))
	for key, list := range values {
		switch {
		case d.secret(key):
			params[key] = logger.Redacted
		case len(list) == 1:
			params[key] = list[0]
		default:
			params[key] = list
		}
	}

	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(params); err != nil {
		return marker("query", int64(len(rawQuery)))
	}
	out := newCutText(d.MaxBytes, encoded.Len())
	out.write(bytes.TrimSuffix(encoded.Bytes(), []byte("\n")))
	return out.String()
}

// body returns what was read through c, of a body with contentType, as the member body; "" when nothing was.
func (d RequestData) body(contentType string, c *capture) string {
	if c == nil || c.read == 0 {
		return ""
	}
	copied := c.copied.Bytes()
	if !c.whole() || !json.Valid(copied) {
		return marker(mediaType(contentType), c.read)
	}

	out := newCutText(d.MaxBytes, len(copied))
	d.redactJSON(copied, out)
	return out.String()
}

// redactJSON writes data, which json.Valid accepts, to out without the whitespace between its tokens and with
// the value of every secret key replaced with logger.Redacted, everything else as written.
func (d RequestData) redactJSON(data []byte, out *cutText) {
	var inObject []bool
	key := false
	from := 0
	for i := 0; i < len(data); {
		switch data[i] {
		case ' ', '\t', '\n', '\r':
			out.write(data[from:i])
			i = skipSpace(data, i)
			from = i
		case '{', '[':
			inObject = append(inObject, data[i] == '{')
			key = data[i] == '{'
			i++
		case '}', ']':
			inObject = inObject[:len(inObject)-1]
			i++
		case ',':
			key = inObject[len(inObject)-1]
			i++
		case '"':
			end := stringEnd(data, i)
			if key && d.secretKey(data[i:end]) {
				out.write(data[from:end])
				out.writeString(`:"` + logger.Redacted + `"`)
				colon := skipSpace(data, end)
				end = valueEnd(data, skipSpace(data, colon+1))
				from = end
			}
			key = false
			i = end
		default:
			i++
		}
	}
	out.write(data[from:])
}

// secretKey reports whether the object key raw, written with its quotes and escapes, is secret.
func (d RequestData) secretKey(raw []byte) bool {
	if bytes.IndexByte(raw, '\\') < 0 {
		return d.secret(string(raw[1 : len(raw)-1]))
	}
	var key string
	if err := json.Unmarshal(raw, &key); err != nil {
		return true
	}
	return d.secret(key)
}

// secret reports whether the value of key, an unescaped key of a query or a body, is redacted.
func (d RequestData) secret(key string) bool {
	return logger.SecretKey(foldKey(key)) ||
		slices.ContainsFunc(d.RedactKeys, func(name string) bool { return strings.EqualFold(key, name) })
}

// foldKey replaces each non-ASCII character of key with the smallest character of its case-folding orbit, as
// encoding/json does to match a key to a field: the long s becomes S, the Kelvin sign K.
func foldKey(key string) string {
	return strings.Map(func(r rune) rune {
		if r < utf8.RuneSelf {
			return r
		}
		for {
			folded := unicode.SimpleFold(r)
			if folded <= r {
				return folded
			}
			r = folded
		}
	}, key)
}

// stringEnd returns the index just past the closing quote of the JSON string whose opening quote is data[start].
func stringEnd(data []byte, start int) int {
	for i := start + 1; ; i++ {
		quote := bytes.IndexByte(data[i:], '"')
		if quote < 0 {
			return len(data)
		}
		i += quote
		backslashes := 0
		for data[i-1-backslashes] == '\\' {
			backslashes++
		}
		if backslashes%2 == 0 {
			return i + 1
		}
	}
}

// valueEnd returns the index just past the JSON value that starts at data[start].
func valueEnd(data []byte, start int) int {
	switch data[start] {
	case '"':
		return stringEnd(data, start)
	case '{', '[':
		depth := 0
		for i := start; i < len(data); {
			switch data[i] {
			case '"':
				i = stringEnd(data, i)
				continue
			case '{', '[':
				depth++
			case '}', ']':
				depth--
				if depth == 0 {
					return i + 1
				}
			}
			i++
		}
		return len(data)
	}
	for i := start; i < len(data); i++ {
		switch data[i] {
		case ',', '}', ']', ' ', '\t', '\n', '\r':
			return i
		}
	}
	return len(data)
}

// skipSpace returns the index of the first byte of data at or after i that is not JSON whitespace.
func skipSpace(data []byte, i int) int {
	for i < len(data) && (data[i] == ' ' || data[i] == '\t' || data[i] == '\n' || data[i] == '\r') {
		i++
	}
	return i
}

// cut returns text, or, when it is longer than limit bytes, its longest prefix of at most limit bytes that does
// not end inside a UTF-8 sequence followed by …[truncated, <n> bytes], n its length, as cutText.String does.
func cut(text string, limit int64) string {
	if int64(len(text)) <= limit {
		return text
	}
	out := newCutText(limit, len(text))
	out.writeString(text)
	return out.String()
}

// cutText keeps the first limit bytes written to it and counts them all.
type cutText struct {
	head  []byte
	limit int64
	size  int64
}

// newCutText returns a cutText that keeps limit bytes, with room for sizeHint of them.
func newCutText(limit int64, sizeHint int) *cutText {
	return &cutText{
		head:  make([]byte, 0, min(limit, int64(sizeHint))),
		limit: limit,
	}
}

func (t *cutText) write(p []byte) {
	if room := t.limit - int64(len(t.head)); room > 0 {
		t.head = append(t.head, p[:min(int64(len(p)), room)]...)
	}
	t.size += int64(len(p))
}

func (t *cutText) writeString(s string) {
	if room := t.limit - int64(len(t.head)); room > 0 {
		t.head = append(t.head, s[:min(int64(len(s)), room)]...)
	}
	t.size += int64(len(s))
}

// String returns the text written, or, when it is longer than the limit, its longest prefix of at most limit
// bytes that does not end inside a UTF-8 sequence followed by …[truncated, <n> bytes], n its length.
func (t *cutText) String() string {
	if t.size <= t.limit {
		return string(t.head)
	}
	return string(t.head[:runeBoundary(t.head)]) + "…[truncated, " + strconv.FormatInt(t.size, 10) + " bytes]"
}

// runeBoundary returns the length of the longest prefix of text that does not end inside a UTF-8 sequence.
func runeBoundary(text []byte) int {
	start := len(text) - 1
	for start > 0 && len(text)-start < utf8.UTFMax && !utf8.RuneStart(text[start]) {
		start--
	}
	if start >= 0 && !utf8.FullRune(text[start:]) {
		return start
	}
	return len(text)
}

// marker stands for content a record leaves out: [<kind>, <size> bytes].
func marker(kind string, size int64) string {
	return "[" + kind + ", " + strconv.FormatInt(size, 10) + " bytes]"
}

// mediaType returns the media type of contentType, or unknown when it is absent, does not parse or is longer
// than maxMediaTypeBytes.
func mediaType(contentType string) string {
	parsed, _, err := mime.ParseMediaType(contentType)
	if err != nil || len(parsed) > maxMediaTypeBytes {
		return "unknown"
	}
	return parsed
}

// capture is a request body that copies up to maxCaptureBytes of what is read through it and counts every byte
// read. Once data arrives, the copy makes room for the body's length, when known, up to maxPresizeBytes, and
// grows past that only with the bytes read.
type capture struct {
	body io.ReadCloser
	// length is the body's Content-Length, or -1 when it is unknown.
	length int64
	copied bytes.Buffer
	read   int64
	eof    bool
}

func (c *capture) Read(p []byte) (int, error) {
	n, err := c.body.Read(p)
	if n > 0 && c.copied.Cap() == 0 && c.length > 0 {
		c.copied.Grow(int(min(c.length, maxPresizeBytes)))
	}
	c.read += int64(n)
	c.copied.Write(p[:min(n, maxCaptureBytes-c.copied.Len())])
	if errors.Is(err, io.EOF) {
		c.eof = true
	}
	return n, err
}

func (c *capture) Close() error {
	return c.body.Close()
}

// whole reports whether the copy holds the whole body: it was read to its end or to its length, within
// maxCaptureBytes.
func (c *capture) whole() bool {
	return (c.eof || c.read == c.length) && c.read == int64(c.copied.Len())
}
