package fakepay

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"time"
)

// SignatureHeader carries the signature of a webhook, as Sign makes it.
const SignatureHeader = "Fakepay-Signature"

// Sign returns the signature of a webhook with the body, sent at at: "t=<unix>,v1=<hex>", the time in seconds and the
// HMAC-SHA256 with secret of that time, a dot and the body.
func Sign(secret []byte, at time.Time, body []byte) string {
	sent := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(sent + "."))
	mac.Write(body)
	return "t=" + sent + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}
