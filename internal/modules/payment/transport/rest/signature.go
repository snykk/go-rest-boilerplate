package rest

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// signatureHeader carries the signature of a webhook: t=<unix seconds>,v1=<hex>, where the hex is the HMAC-SHA256,
// under the webhook secret, of the seconds, a dot and the body.
const signatureHeader = "Fakepay-Signature"

// Clock provides the current time.
type Clock interface {
	// Now returns the current time.
	Now() time.Time
}

// Verifier tells the provider's webhooks from anyone else's. It is safe for concurrent use when its clock is.
type Verifier struct {
	secret    config.Secret
	tolerance time.Duration
	clock     Clock
}

// NewVerifier returns a Verifier of webhooks signed with secret at most tolerance before or after clock's now.
func NewVerifier(secret config.Secret, tolerance time.Duration, clock Clock) *Verifier {
	return &Verifier{secret: secret, tolerance: tolerance, clock: clock}
}

// Verify reports whether signature, as signatureHeader carries it, is the provider's for body and recent, so a webhook
// someone recorded cannot be sent again later. It compares in constant time.
func (v *Verifier) Verify(signature string, body []byte) bool {
	timePart, hexPart, found := strings.Cut(signature, ",")
	signedAt, hasTime := strings.CutPrefix(timePart, "t=")
	encoded, hasCode := strings.CutPrefix(hexPart, "v1=")
	if !found || !hasTime || !hasCode {
		return false
	}
	seconds, err := strconv.ParseInt(signedAt, 10, 64)
	if err != nil || v.clock.Now().Sub(time.Unix(seconds, 0)).Abs() > v.tolerance {
		return false
	}
	code, err := hex.DecodeString(encoded)
	if err != nil {
		return false
	}

	expected := hmac.New(sha256.New, []byte(v.secret.Reveal()))
	expected.Write([]byte(signedAt + "."))
	expected.Write(body)
	return hmac.Equal(code, expected.Sum(nil))
}
