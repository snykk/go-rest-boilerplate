package fakepay_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
)

// The HTTP sender posts the body with its signature, and takes any answer but a 2xx, or none, as an error.
func TestHTTPSender(t *testing.T) {
	tCases := []struct {
		name    string
		status  int
		wantErr bool
	}{
		{name: "a webhook taken", status: http.StatusOK},
		{name: "a webhook refused", status: http.StatusUnauthorized, wantErr: true},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			var body, signature, contentType string
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				read, _ := io.ReadAll(r.Body)
				body, signature = string(read), r.Header.Get("Fakepay-Signature")
				contentType = r.Header.Get("Content-Type")
				w.WriteHeader(tc.status)
			}))
			defer server.Close()

			err := fakepay.NewHTTPSender().Send(t.Context(), server.URL, []byte(`{}`), "t=1,v1=ab")

			if (err != nil) != tc.wantErr {
				t.Errorf("Send = %v, want an error: %t", err, tc.wantErr)
			}
			if body != `{}` || signature != "t=1,v1=ab" || contentType != "application/json" {
				t.Errorf("request = %s %s %s, want application/json {} t=1,v1=ab", contentType, body, signature)
			}
		})
	}

	if err := fakepay.NewHTTPSender().Send(t.Context(), "http://127.0.0.1:1", nil, ""); err == nil {
		t.Error("Send to nobody = nil, want an error")
	}
}
