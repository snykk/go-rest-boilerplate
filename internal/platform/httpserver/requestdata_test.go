package httpserver_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"

	"github.com/snykk/go-rest-boilerplate/internal/platform/httpserver"
	"github.com/snykk/go-rest-boilerplate/internal/platform/logger"
)

// decodeBody decodes the body as an endpoint does and answers 204, or the problem DecodeJSON returns.
func decodeBody(w http.ResponseWriter, r *http.Request) {
	if problem := httpserver.DecodeJSON(r, &map[string]any{}); problem != nil {
		httpserver.WriteProblem(w, r, *problem)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// refuseBody decodes the body and answers a 422 validation_failed problem.
func refuseBody(w http.ResponseWriter, r *http.Request) {
	if problem := httpserver.DecodeJSON(r, &map[string]any{}); problem != nil {
		httpserver.WriteProblem(w, r, *problem)
		return
	}
	httpserver.WriteProblem(w, r, httpserver.ValidationProblem(nil))
}

// readBody reads the whole body and answers with the number of bytes it read, or 500 when reading fails.
func readBody(w http.ResponseWriter, r *http.Request) {
	read, err := io.Copy(io.Discard, r.Body)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	fmt.Fprint(w, read)
}

// readLength reads exactly Content-Length bytes of the body, never asking for its end, and answers 204, or 500
// when reading fails.
func readLength(w http.ResponseWriter, r *http.Request) {
	if _, err := io.ReadFull(r.Body, make([]byte, r.ContentLength)); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// multipartBody returns a multipart body with one part, a password field, and its Content-Type.
func multipartBody(t *testing.T) (body, contentType string) {
	t.Helper()
	var buffer bytes.Buffer
	form := multipart.NewWriter(&buffer)
	if err := form.WriteField("password", "hunter2"); err != nil {
		t.Fatalf("WriteField = %v", err)
	}
	if err := form.Close(); err != nil {
		t.Fatalf("Close = %v", err)
	}
	return buffer.String(), form.FormDataContentType()
}

// AccessLog writes the request's query and the body its handler read into the group request of the record. A
// body that is one JSON value, whatever its Content-Type, is written as sent, keys in their order, without the
// whitespace between tokens, and a query as JSON; in both the value of every secret key is redacted at any
// depth. Any other body, or one longer than the copy, gets a marker of its media type and size. Each is cut at
// MaxBytes after its redaction, on a UTF-8 boundary. MaxBytes 0 keeps neither and leaves the body as it is, a
// body the handler never read is not written, one read to its Content-Length is whole, the handler still
// meets BodyLimit, and no secret value reaches the log.
func TestAccessLogRequestData(t *testing.T) {
	standard := httpserver.RequestData{MaxBytes: 4096}
	multipartContent, multipartType := multipartBody(t)
	redactedLong := `{"a":"` + strings.Repeat("x", 60) + `","password":"[REDACTED]"}`
	const smallLimit = 10
	tCases := []struct {
		name        string
		data        httpserver.RequestData
		bodyLimit   int64 // the limit of a BodyLimit after AccessLog; 0 means none
		query       string
		contentType string
		body        string
		handle      http.HandlerFunc
		wantStatus  int      // 0 means any
		wantRead    int64    // the bytes the handler read; 0 means not checked
		wantQuery   string   // "" means no request.query
		wantBody    string   // "" means no request.body
		wantCode    string   // "" means not checked
		wantOwnBody bool     // the handler reads the request's own body, not one that copies it
		secrets     []string // values that must not appear in the log
	}{
		{
			name:        "secret keys are redacted at any depth",
			data:        standard,
			contentType: "application/json",
			body: `{"email":"ada@example.com","password":"hunter2","profile":{"api_key":"k1","name":"Ada"},` +
				`"items":[{"token":"t1","sku":"A"}]}`,
			handle: decodeBody,
			wantBody: `{"email":"ada@example.com","password":"[REDACTED]","profile":{"api_key":"[REDACTED]","name":"Ada"},` +
				`"items":[{"token":"[REDACTED]","sku":"A"}]}`,
			secrets: []string{"hunter2", "k1", "t1"},
		},
		{
			name:        "a secret key holding an object is redacted whole",
			data:        standard,
			contentType: "application/json",
			body:        `{"secret":{"a":1},"n":2}`,
			handle:      decodeBody,
			wantBody:    `{"secret":"[REDACTED]","n":2}`,
			secrets:     []string{`{"a":1}`},
		},
		{
			name:        "redact keys are matched whole, in any case",
			data:        httpserver.RequestData{MaxBytes: 4096, RedactKeys: []string{"code"}},
			contentType: "application/json",
			body:        `{"CODE":"042917","country_code":"ID"}`,
			handle:      refuseBody,
			wantStatus:  422,
			wantBody:    `{"CODE":"[REDACTED]","country_code":"ID"}`,
			wantCode:    "validation_failed",
			secrets:     []string{"042917"},
		},
		{
			name:        "secret words are matched in any case",
			data:        standard,
			contentType: "application/json",
			body:        `{"Password":"p1","API_KEY":"k2"}`,
			handle:      decodeBody,
			wantBody:    `{"Password":"[REDACTED]","API_KEY":"[REDACTED]"}`,
			secrets:     []string{"p1", "k2"},
		},
		{
			name:        "secret words are matched in the case folds encoding/json accepts",
			data:        standard,
			contentType: "application/json",
			body:        "{\"pa\u017f\u017fword\":\"hunter3\",\"to\u212aen\":\"hunter4\"}",
			handle:      decodeBody,
			wantBody:    "{\"pa\u017f\u017fword\":\"[REDACTED]\",\"to\u212aen\":\"[REDACTED]\"}",
			secrets:     []string{"hunter3", "hunter4"},
		},
		{
			name:        "numbers are kept as written",
			data:        standard,
			contentType: "application/json",
			body:        `{"amount":12345678901234567890,"rate":1.50}`,
			handle:      decodeBody,
			wantBody:    `{"amount":12345678901234567890,"rate":1.50}`,
		},
		{
			name:        "a top-level array is written with the keys inside it redacted",
			data:        standard,
			contentType: "application/json",
			body:        `[{"password":"x"},{"sku":"A"}]`,
			handle:      readBody,
			wantBody:    `[{"password":"[REDACTED]"},{"sku":"A"}]`,
			secrets:     []string{"x"},
		},
		{
			name:        "a scalar is written",
			data:        standard,
			contentType: "application/json",
			body:        `"text"`,
			handle:      readBody,
			wantBody:    `"text"`,
		},
		{
			name:        "a JSON body under a form label is written redacted",
			data:        standard,
			contentType: "application/x-www-form-urlencoded",
			body:        `{"email":"a@b.c","password":"p&w=x"}`,
			handle:      decodeBody,
			wantBody:    `{"email":"a@b.c","password":"[REDACTED]"}`,
			secrets:     []string{"p&w=x"},
		},
		{
			name:        "a JSON body under text/plain is written",
			data:        standard,
			contentType: "text/plain",
			body:        `{"title":"T"}`,
			handle:      decodeBody,
			wantBody:    `{"title":"T"}`,
		},
		{
			name:        "whitespace between tokens is dropped and strings keep their escapes",
			data:        standard,
			contentType: "application/json",
			body:        "{ \"t\" : \"a\\u00e9 \\\"b\\\"\" ,\n\t\"n\" : [ 1 , 2 ] }",
			handle:      decodeBody,
			wantBody:    `{"t":"a\u00e9 \"b\"","n":[1,2]}`,
		},
		{
			name:        "whitespace around a secret key's colon is skipped with a scalar value",
			data:        standard,
			contentType: "application/json",
			body:        `{"token" : "Z08" , "a" : 1}`,
			handle:      decodeBody,
			wantBody:    `{"token":"[REDACTED]","a":1}`,
			secrets:     []string{"Z08"},
		},
		{
			name:        "whitespace around a secret key's colon is skipped with a container value",
			data:        standard,
			contentType: "application/json",
			body:        "{\"token\"\n:\t{ \"k\" : \"Z09\" }\n}",
			handle:      decodeBody,
			wantBody:    `{"token":"[REDACTED]"}`,
			secrets:     []string{"Z09"},
		},
		{
			name:        "an escaped secret key is matched unescaped and written as sent",
			data:        standard,
			contentType: "application/json",
			body:        `{"pass\u0077ord":"hunter2"}`,
			handle:      decodeBody,
			wantBody:    `{"pass\u0077ord":"[REDACTED]"}`,
			secrets:     []string{"hunter2"},
		},
		{
			name:        "a key sent twice is written twice, redacted each time",
			data:        standard,
			contentType: "application/json",
			body:        `{"token":"t1","token":"t2"}`,
			handle:      readBody,
			wantBody:    `{"token":"[REDACTED]","token":"[REDACTED]"}`,
			secrets:     []string{"t1", "t2"},
		},
		{
			name:        "a secret word in an array is a value, not a key",
			data:        standard,
			contentType: "application/json",
			body:        `{"tags":["a","token","b"],"token":"t1"}`,
			handle:      decodeBody,
			wantBody:    `{"tags":["a","token","b"],"token":"[REDACTED]"}`,
			secrets:     []string{"t1"},
		},
		{
			name:        "HTML characters are written as they are",
			data:        standard,
			contentType: "application/json",
			body:        `{"title":"<b>&</b>"}`,
			handle:      decodeBody,
			wantBody:    `{"title":"<b>&</b>"}`,
		},
		{
			name:        "a real form gets a marker",
			data:        standard,
			contentType: "application/x-www-form-urlencoded",
			body:        "password=hunter2&email=a",
			handle:      readBody,
			wantBody:    "[application/x-www-form-urlencoded, 24 bytes]",
			secrets:     []string{"hunter2"},
		},
		{
			name:        "a multipart body gets a marker",
			data:        standard,
			contentType: multipartType,
			body:        multipartContent,
			handle:      readBody,
			wantBody:    fmt.Sprintf("[multipart/form-data, %d bytes]", len(multipartContent)),
			secrets:     []string{"hunter2"},
		},
		{
			name:        "a malformed JSON body gets a marker",
			data:        standard,
			contentType: "application/json",
			body:        `{"password":"hunter2"`,
			handle:      decodeBody,
			wantBody:    "[application/json, 21 bytes]",
			secrets:     []string{"hunter2"},
		},
		{
			name:        "a body of two JSON values gets a marker",
			data:        standard,
			contentType: "application/json",
			body:        `{"a":1}{"password":"hunter2"}`,
			handle:      readBody,
			wantBody:    "[application/json, 29 bytes]",
			secrets:     []string{"hunter2"},
		},
		{
			name:     "a body without a content type that is not JSON gets a marker",
			data:     standard,
			body:     "abc",
			handle:   readBody,
			wantBody: "[unknown, 3 bytes]",
		},
		{
			name:        "a media type of 255 bytes is written",
			data:        standard,
			contentType: "application/" + strings.Repeat("x", 243),
			body:        "abc",
			handle:      readBody,
			wantBody:    "[application/" + strings.Repeat("x", 243) + ", 3 bytes]",
		},
		{
			name:        "a media type longer than 255 bytes is written as unknown",
			data:        standard,
			contentType: "application/" + strings.Repeat("x", 244),
			body:        "abc",
			handle:      readBody,
			wantBody:    "[unknown, 3 bytes]",
		},
		{
			name:        "a body read to its Content-Length without reaching its end is written",
			data:        standard,
			contentType: "application/json",
			body:        `{"password":"hunter2","n":1}`,
			handle:      readLength,
			wantBody:    `{"password":"[REDACTED]","n":1}`,
			secrets:     []string{"hunter2"},
		},
		{
			name:        "a body is cut after its redaction",
			data:        httpserver.RequestData{MaxBytes: 40},
			contentType: "application/json",
			body:        `{"a":"` + strings.Repeat("x", 60) + `","password":"hunter2"}`,
			handle:      decodeBody,
			wantBody:    redactedLong[:40] + "…[truncated, " + strconv.Itoa(len(redactedLong)) + " bytes]",
			secrets:     []string{"hunter2"},
		},
		{
			name:        "a body is cut on a UTF-8 boundary",
			data:        httpserver.RequestData{MaxBytes: 10},
			contentType: "application/json",
			body:        `{"t":"ééééé"}`,
			handle:      decodeBody,
			wantBody:    `{"t":"éé…[truncated, 18 bytes]`,
		},
		{
			name:        "a body cut inside a character loses the whole character",
			data:        httpserver.RequestData{MaxBytes: 9},
			contentType: "application/json",
			body:        `{"t":"ééééé"}`,
			handle:      decodeBody,
			wantBody:    `{"t":"é…[truncated, 18 bytes]`,
		},
		{
			name:        "MaxBytes 0 keeps no body and no query",
			data:        httpserver.RequestData{},
			query:       "q=1",
			contentType: "application/json",
			body:        `{"password":"hunter2"}`,
			handle:      decodeBody,
			wantOwnBody: true,
			secrets:     []string{"hunter2"},
		},
		{
			name:        "a body the handler never read is not written",
			data:        standard,
			contentType: "application/json",
			body:        `{"password":"hunter2"}`,
			handle:      ok,
			secrets:     []string{"hunter2"},
		},
		{
			name:      "a query is written with its secret parameters redacted",
			data:      standard,
			query:     "q=go&token=abc&tag=a&tag=b",
			handle:    ok,
			wantQuery: `{"q":"go","tag":["a","b"],"token":"[REDACTED]"}`,
			secrets:   []string{"abc"},
		},
		{
			name:      "a query that does not parse gets a marker",
			data:      standard,
			query:     "token=abc;x=1",
			handle:    ok,
			wantQuery: "[query, 13 bytes]",
			secrets:   []string{"abc"},
		},
		{
			name:      "a query is cut after its redaction",
			data:      httpserver.RequestData{MaxBytes: 20},
			query:     "q=go&token=abc123",
			handle:    ok,
			wantQuery: `{"q":"go","token":"[…[truncated, 31 bytes]`,
			secrets:   []string{"abc123"},
		},
		{
			name:      "redact keys apply to a query",
			data:      httpserver.RequestData{MaxBytes: 4096, RedactKeys: []string{"code"}},
			query:     "code=042917&country_code=ID",
			handle:    ok,
			wantQuery: `{"code":"[REDACTED]","country_code":"ID"}`,
			secrets:   []string{"042917"},
		},
		{
			name:      "a query keeps HTML characters as they are",
			data:      standard,
			query:     "q=%3Cb%3E%26",
			handle:    ok,
			wantQuery: `{"q":"<b>&"}`,
		},
		{
			name:        "a body over the body limit answers 413 and gets a marker, though what was read parses",
			data:        standard,
			bodyLimit:   smallLimit,
			contentType: "application/json",
			body:        "12345678901234567890",
			handle:      decodeBody,
			wantStatus:  413,
			wantBody:    fmt.Sprintf("[application/json, %d bytes]", smallLimit+1),
		},
		{
			name:        "a body over the capture limit is read in full and gets a marker",
			data:        standard,
			bodyLimit:   4 << 20,
			contentType: "application/json",
			body:        `"` + strings.Repeat("x", 2<<20) + `"`,
			handle:      readBody,
			wantRead:    2097154,
			wantBody:    "[application/json, 2097154 bytes]",
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			var handled io.ReadCloser
			middlewares := []httpserver.Middleware{httpserver.AccessLog(newJSONLogger(t, &logs), nil, tc.data)}
			if tc.bodyLimit != 0 {
				middlewares = append(middlewares, httpserver.BodyLimit(tc.bodyLimit))
			}
			handler := httpserver.Chain(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				handled = r.Body
				tc.handle(w, r)
			}), middlewares...)
			target := "/v1/orders"
			if tc.query != "" {
				target += "?" + tc.query
			}
			request := httptest.NewRequest("POST", target, strings.NewReader(tc.body))
			if tc.contentType != "" {
				request.Header.Set("Content-Type", tc.contentType)
			}
			recorder := httptest.NewRecorder()

			handler.ServeHTTP(recorder, request)

			if tc.wantStatus != 0 && recorder.Code != tc.wantStatus {
				t.Errorf("status = %d, want %d", recorder.Code, tc.wantStatus)
			}
			if read := recorder.Body.String(); tc.wantRead != 0 && read != strconv.FormatInt(tc.wantRead, 10) {
				t.Errorf("bytes read = %s, want %d", read, tc.wantRead)
			}
			if tc.wantOwnBody && handled != request.Body {
				t.Errorf("handler's body = %T, want the request's own %T", handled, request.Body)
			}
			record := logRecord(t, &logs)
			if tc.wantQuery == "" && tc.wantBody == "" && record["request"] != nil {
				t.Errorf("request = %v, want no request group", record["request"])
			}
			group, _ := record["request"].(map[string]any)
			for key, want := range map[string]string{"query": tc.wantQuery, "body": tc.wantBody} {
				got, present := group[key]
				switch {
				case want == "" && present:
					t.Errorf("request.%s = %v, want none", key, got)
				case want != "" && got != want:
					t.Errorf("request.%s = %v, want %s", key, got, want)
				}
			}
			if tc.wantCode != "" && record["code"] != tc.wantCode {
				t.Errorf("code = %v, want %s", record["code"], tc.wantCode)
			}
			for _, secret := range tc.secrets {
				if strings.Contains(logs.String(), secret) || strings.Contains(fmt.Sprint(record), secret) {
					t.Errorf("log = %s, want no %q in it", logs.String(), secret)
				}
			}
		})
	}
}

// AccessLog builds no record its logger does not enable: under a logger at WARN, a 2xx request whose handler
// reads a JSON body of almost 64 KiB writes nothing and costs at most maxAllocs allocations, where building the
// record costs thousands, since redacting the body allocates for each key in camel case it checks.
func TestAccessLogFilteredRecord(t *testing.T) {
	const maxAllocs = 100
	var logs bytes.Buffer
	log, err := logger.New(&logs, logger.Options{
		Level:  slog.LevelWarn,
		Format: "json",
	})
	if err != nil {
		t.Fatalf("logger.New = %v", err)
	}
	handler := httpserver.AccessLog(log, nil, httpserver.RequestData{MaxBytes: 4096})(http.HandlerFunc(readBody))
	item := `{"productId":"p-1","unitPrice":"9.90"}`
	body := "[" + strings.Repeat(item+",", (64<<10)/(len(item)+1)-1) + item + "]"

	allocs := testing.AllocsPerRun(20, func() {
		handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/v1/orders", strings.NewReader(body)))
	})

	if logs.Len() != 0 {
		t.Errorf("log = %s, want no record", logs.String())
	}
	if allocs > maxAllocs {
		t.Errorf("allocations per request = %v, want at most %d", allocs, maxAllocs)
	}
}

// bodyRecorder is a slog.Handler that keeps, in body, the member body of the group request of each record.
type bodyRecorder struct {
	body *string
}

func (h bodyRecorder) Enabled(context.Context, slog.Level) bool { return true }

func (h bodyRecorder) Handle(_ context.Context, record slog.Record) error {
	record.Attrs(func(attr slog.Attr) bool {
		if attr.Key != "request" {
			return true
		}
		for _, member := range attr.Value.Group() {
			if member.Key == "body" {
				*h.body = member.Value.String()
			}
		}
		return false
	})
	return nil
}

func (h bodyRecorder) WithAttrs([]slog.Attr) slog.Handler { return h }

func (h bodyRecorder) WithGroup(string) slog.Handler { return h }

// writtenBody returns the member body AccessLog with data writes for a request with body that its handler reads
// in full, or "" when it writes none.
func writtenBody(body string, data httpserver.RequestData) string {
	var written string
	handler := httpserver.AccessLog(slog.New(bodyRecorder{body: &written}), nil, data)(http.HandlerFunc(readBody))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/v1/orders", strings.NewReader(body)))
	return written
}

// treeRedacted is the body AccessLog writes for data, by another route: data decoded into a tree with numbers as
// written, the value of every secret key replaced with logger.Redacted, and the tree encoded again, keys sorted.
// ok is false when data is not one JSON value.
func treeRedacted(data string, redactKeys []string) (redacted string, ok bool) {
	decoder := json.NewDecoder(strings.NewReader(data))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", false
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return "", false
	}

	redactTree(value, redactKeys)
	var encoded strings.Builder
	encoder := json.NewEncoder(&encoded)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return "", false
	}
	return strings.TrimSuffix(encoded.String(), "\n"), true
}

// redactTree replaces, in place, the value of every secret key at any depth of value with logger.Redacted.
func redactTree(value any, redactKeys []string) {
	switch value := value.(type) {
	case map[string]any:
		for key, member := range value {
			if treeSecret(key, redactKeys) {
				value[key] = logger.Redacted
				continue
			}
			redactTree(member, redactKeys)
		}
	case []any:
		for _, element := range value {
			redactTree(element, redactKeys)
		}
	}
}

// treeSecret reports whether key is secret: logger.SecretKey reports it with each character folded as
// encoding/json folds it to match a field, or it is one of redactKeys in any case.
func treeSecret(key string, redactKeys []string) bool {
	folded := strings.Map(func(r rune) rune {
		for {
			next := unicode.SimpleFold(r)
			if next <= r {
				return next
			}
			r = next
		}
	}, key)
	return logger.SecretKey(folded) ||
		slices.ContainsFunc(redactKeys, func(name string) bool { return strings.EqualFold(key, name) })
}

// decodeNumbers decodes text as one JSON value, numbers as json.Number.
func decodeNumbers(text string) (any, error) {
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.UseNumber()
	var value any
	err := decoder.Decode(&value)
	return value, err
}

// FuzzRedactBody checks the body AccessLog writes against treeRedacted. A body that is one JSON value is written
// as valid JSON with the value of treeRedacted's, a secret value of the seeds appears in it only where
// treeRedacted keeps it too, and cut at half its length it is a prefix of itself on a UTF-8 boundary followed by
// its full length. Any other body gets a marker.
func FuzzRedactBody(f *testing.F) {
	redactKeys := []string{"code"}
	secrets := []string{"hunter2", "hunter3", "hunter4", "k1", "k2", "p1", "S02", "S03", "S04", "S05a", "S05b", "S11",
		"S12", "S16", "S18", "S19", "S21", "S22", "S23", "S24", "S25", "S26", "S27", "S30", "S31", "S32", "S33", "S34",
		"S35", "S36", "S37"}
	seeds := []string{
		`{"email":"ada@example.com","password":"hunter2","profile":{"api_key":"k1","name":"Ada"},` +
			`"items":[{"token":"t1","sku":"A"}]}`,
		`{"secret":{"a":1},"n":2}`,
		`{"CODE":"042917","country_code":"ID"}`,
		`{"Password":"p1","API_KEY":"k2"}`,
		"{\"pa\u017f\u017fword\":\"hunter3\",\"to\u212aen\":\"hunter4\"}",
		`{"amount":12345678901234567890,"rate":1.50}`,
		`[{"password":"x"},{"sku":"A"}]`,
		`"text"`,
		`{"email":"a@b.c","password":"p&w=x"}`,
		"password=hunter2&email=a",
		`{"password":"hunter2"`,
		`{"a":1}{"password":"hunter2"}`,
		"abc",
		`{"t":"ééééé"}`,
		"{ \"t\" : \"a\\u00e9 \\\"b\\\"\" ,\n\t\"n\" : [ 1 , 2 ] }",
		`{"pass\u0077ord":"hunter2"}`,
		`{"token":"t1","token":"t2"}`,
		`{"title":"<b>&</b>"}`,
		`{"tags":["a","token","b"],"token":"t1"}`,
		`{"a":[[{"token":"S02"}]]}`,
		`{"Authorization":"S03"}`,
		`{"x":{"y":{"cookie":["S04"]}}}`,
		"{\"secret\":\"S11\"}  \n",
		"\xef\xbb\xbf{\"password\":\"S12\"}",
		"{\"PRIVATE_\u212aEY\":\"S16\"}",
		`{"tokens":["S18","S18b"]}`,
		strings.Repeat(`{"a":`, 200) + `{"passwd":"S19"}` + strings.Repeat(`}`, 200),
		`{"secret_n":123456789}`,
		`{"pa\"ss":"v","password":"S21"}`,
		`{"\\":"S22","api_key":{"\"}":"S23"}}`,
		`{"k":"} ] , \" {","token":"S24"}`,
		"{\"password\":\"S25\xff\",\"n\xff\":1}",
		`{"\ud800password":"S26"}`,
		`{"password":null,"token":true,"secret":-1.5e+10,"cookie":[],"api_key":{"code":"S27"}}`,
		`{"password":"S05a","password":"S05b"}`,
		`{"token" : "S30" , "a" : 1}`,
		"{\"token\"\n:\t{ \"k\" : \"S31\" }\n}",
		`{"pa\u017f\u017fword":"S32"}`,
		`{"api_\u212aey":"S33"}`,
		`{"token":` + strings.Repeat("[", 5000) + `"S34"` + strings.Repeat("]", 5000) + `,"a":1}`,
		`{"a":{},"b":[],"token":"S35"}`,
		`[{},"token",{"token":"S36"}]`,
		`{"token":["S37\"]","b}",{"c":"]"}],"x":1}`,
		`[]`,
		`{}`,
		`0`,
		`null`,
		`[[[]]]`,
		` `,
	}
	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, body string) {
		full := writtenBody(body, httpserver.RequestData{MaxBytes: 1 << 30, RedactKeys: redactKeys})
		want, ok := treeRedacted(body, redactKeys)
		switch {
		case body == "":
			if full != "" {
				t.Fatalf("body = %q, want none", full)
			}
			return
		case !ok:
			if marker := fmt.Sprintf("[unknown, %d bytes]", len(body)); full != marker {
				t.Fatalf("body = %q, want %q", full, marker)
			}
			return
		}

		got, err := decodeNumbers(full)
		wantValue, _ := decodeNumbers(want)
		if !json.Valid([]byte(full)) || err != nil || !reflect.DeepEqual(got, wantValue) {
			t.Fatalf("body = %s, want the value of %s", full, want)
		}
		for _, secret := range secrets {
			if strings.Contains(full, secret) && !strings.Contains(want, secret) {
				t.Fatalf("body = %s, want no %q in it", full, secret)
			}
		}

		limit := len(full) / 2
		if limit == 0 {
			return
		}
		cut := writtenBody(body, httpserver.RequestData{MaxBytes: int64(limit), RedactKeys: redactKeys})
		prefix, found := strings.CutSuffix(cut, fmt.Sprintf("…[truncated, %d bytes]", len(full)))
		if !found || !strings.HasPrefix(full, prefix) || len(prefix) > limit || len(prefix) <= limit-utf8.UTFMax ||
			utf8.ValidString(full) && !utf8.ValidString(prefix) {
			t.Fatalf("body cut at %d = %q, want a prefix of %q on a UTF-8 boundary, then its length", limit, cut, full)
		}
	})
}

// itemsBody returns a JSON object of size bytes: items, each with a secret token, and a padding string.
func itemsBody(size int) string {
	var body strings.Builder
	body.WriteString(`{"items":[`)
	for i := 0; body.Len() < size-200; i++ {
		if i > 0 {
			body.WriteByte(',')
		}
		fmt.Fprintf(&body, `{"sku":"SKU-%06d","quantity":%d,"token":"t-%d"}`, i, i%10, i)
	}
	body.WriteString(`],"pad":"`)
	body.WriteString(strings.Repeat("x", size-body.Len()-2))
	body.WriteString(`"}`)
	return body.String()
}

// zerosBody returns a JSON array of zeros of size bytes.
func zerosBody(size int) string {
	var body strings.Builder
	body.WriteString("[0")
	for body.Len() < size-2 {
		body.WriteString(",0")
	}
	body.WriteString(strings.Repeat(" ", size-body.Len()-1))
	body.WriteString("]")
	return body.String()
}

// BenchmarkAccessLogRequestData measures AccessLog with a written record around a handler that reads a JSON
// body: 4 KiB or 1 MiB of items, or 1 MiB of zeros in an array. It covers the copy, the redaction and the cut
// at 4096 bytes.
func BenchmarkAccessLogRequestData(b *testing.B) {
	log, err := logger.New(io.Discard, logger.Options{
		Level:  slog.LevelDebug,
		Format: "json",
	})
	if err != nil {
		b.Fatalf("logger.New = %v", err)
	}
	handler := httpserver.AccessLog(log, nil, httpserver.RequestData{MaxBytes: 4096})(http.HandlerFunc(readBody))
	tCases := []struct {
		name string
		size int
		body func(size int) string
	}{
		{name: "4KiB_items", size: 4 << 10, body: itemsBody},
		{name: "1MiB_items", size: 1 << 20, body: itemsBody},
		{name: "1MiB_zeros", size: 1 << 20, body: zerosBody},
	}

	for _, tc := range tCases {
		body := tc.body(tc.size)
		if len(body) != tc.size {
			b.Fatalf("len(body) = %d, want %d", len(body), tc.size)
		}
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("POST", "/v1/orders", strings.NewReader(body)))
			}
		})
	}
}
