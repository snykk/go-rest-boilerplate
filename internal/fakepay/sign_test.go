package fakepay_test

import (
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
)

// Sign gives the HMAC-SHA256 any other implementation gives, here openssl's.
func TestSign(t *testing.T) {
	const want = "t=1798448400,v1=d4701e34545a953e74bf9b742505373f112e980fa4510b85c97bb0164010097e"

	if got := fakepay.Sign([]byte("secret"), time.Unix(1798448400, 0), []byte(`{"id":"evt_1"}`)); got != want {
		t.Errorf("Sign = %s, want %s", got, want)
	}
}
