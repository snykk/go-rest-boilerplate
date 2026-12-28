package rest_test

import (
	"strings"
	"testing"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
	"github.com/snykk/go-rest-boilerplate/internal/modules/payment/transport/rest"
	"github.com/snykk/go-rest-boilerplate/internal/platform/config"
)

// Verify accepts what the provider signed with the secret within the tolerance, and nothing else.
func TestVerifierVerify(t *testing.T) {
	const body = `{"id":"evt_1"}`
	sign := func(secret string, at time.Time) string { return fakepay.Sign([]byte(secret), at, []byte(body)) }
	signed := sign(webhookSecret, baseTime)
	seconds, code, _ := strings.Cut(signed, ",")
	tCases := []struct {
		name      string
		signature string
		body      string
		want      bool
	}{
		{name: "signed now", signature: signed, body: body, want: true},
		{name: "signed 5 minutes ago", signature: sign(webhookSecret, baseTime.Add(-tolerance)), body: body, want: true},
		{name: "signed too long ago", signature: sign(webhookSecret, baseTime.Add(-tolerance-time.Second)), body: body},
		{name: "signed too far ahead", signature: sign(webhookSecret, baseTime.Add(tolerance+time.Second)), body: body},
		{name: "another secret", signature: sign("another-secret", baseTime), body: body},
		{name: "another body", signature: signed, body: body + " "},
		{name: "the code of another time", signature: "t=1798448401," + code, body: body},
		{name: "no signature", body: body},
		{name: "no code", signature: seconds, body: body},
		{name: "no time", signature: code, body: body},
		{name: "a time that is no number", signature: "t=now," + code, body: body},
		{name: "a code that is no hex", signature: seconds + ",v1=code", body: body},
		{name: "half a code", signature: signed[:len(signed)-32], body: body},
	}

	verifier := rest.NewVerifier(config.NewSecret(webhookSecret), tolerance, fixedClock{})
	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			if got := verifier.Verify(tc.signature, []byte(tc.body)); got != tc.want {
				t.Errorf("Verify = %t, want %t", got, tc.want)
			}
		})
	}
}
