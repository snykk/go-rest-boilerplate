package fakepay

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"time"
)

// sendTimeout bounds one attempt to send a webhook.
const sendTimeout = 5 * time.Second

// Sender delivers one webhook. A Provider calls it again when it returns an error.
type Sender interface {
	// Send posts body to url with its signature, and returns an error when the receiver did not take it.
	Send(ctx context.Context, url string, body []byte, signature string) error
}

// HTTPSender sends webhooks over HTTP. It is safe for concurrent use.
type HTTPSender struct {
	client *http.Client
}

var _ Sender = (*HTTPSender)(nil)

// NewHTTPSender returns an HTTPSender that gives each webhook 5 seconds.
func NewHTTPSender() *HTTPSender {
	return &HTTPSender{client: &http.Client{Timeout: sendTimeout}}
}

// Send posts body, a JSON document, to url with its signature in SignatureHeader. Any answer but a 2xx is an error.
func (s *HTTPSender) Send(ctx context.Context, url string, body []byte, signature string) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set(SignatureHeader, signature)

	response, err := s.client.Do(request)
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("webhook answered %d", response.StatusCode)
	}
	return nil
}
