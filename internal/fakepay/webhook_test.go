package fakepay_test

import (
	"encoding/json"
	"testing"
	"testing/synctest"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/fakepay"
)

// webhookBody is what a test reads of a webhook.
type webhookBody struct {
	ID     string `json:"id"`
	Type   string `json:"type"`
	Intent struct {
		ID            string `json:"id"`
		Reference     string `json:"reference"`
		Status        string `json:"status"`
		FailureReason string `json:"failure_reason"`
	} `json:"intent"`
}

func decode(t *testing.T, webhook sent) webhookBody {
	t.Helper()
	var body webhookBody
	if err := json.Unmarshal([]byte(webhook.body), &body); err != nil {
		t.Fatalf("webhook %s = %v, want JSON", webhook.body, err)
	}
	return body
}

// Each test token settles the intent at once, and has its own way with the webhook: at once, after the delay, or never.
func TestProviderConfirm(t *testing.T) {
	tCases := []struct {
		token      string
		wantStatus string
		wantReason string
		wantType   string // "" means no webhook
		wantAfter  time.Duration
	}{
		{token: "tok_success", wantStatus: "succeeded", wantType: "payment_intent.succeeded"},
		{
			token:      "tok_declined",
			wantStatus: "failed",
			wantReason: "card_declined",
			wantType:   "payment_intent.payment_failed",
		},
		{
			token:      "tok_delayed",
			wantStatus: "succeeded",
			wantType:   "payment_intent.succeeded",
			wantAfter:  webhookDelay,
		},
		{token: "tok_silent", wantStatus: "succeeded"},
	}

	for _, tc := range tCases {
		t.Run(tc.token, func(t *testing.T) {
			inBubble(t, false, func(t *testing.T, f *fixture) {
				intentID, start := f.intent(t), time.Now()
				f.confirm(t, intentID, tc.token)

				if got := f.call("GET", "/v1/payment_intents/"+intentID, "", ""); field(t, got, "status") != tc.wantStatus {
					t.Errorf("intent = %s, want it %s", got.Body, tc.wantStatus)
				}
				time.Sleep(time.Hour)
				synctest.Wait()
				if tc.wantType == "" {
					if len(f.merchant.webhooks) != 0 {
						t.Errorf("webhooks = %+v, want none", f.merchant.webhooks)
					}
					return
				}
				if len(f.merchant.webhooks) != 1 {
					t.Fatalf("webhooks = %d, want 1", len(f.merchant.webhooks))
				}
				webhook := f.merchant.webhooks[0]
				if after := webhook.at.Sub(start); after != tc.wantAfter || webhook.url != webhookURL {
					t.Errorf("webhook = to %s after %v, want %s after %v", webhook.url, after, webhookURL, tc.wantAfter)
				}
				want := fakepay.Sign([]byte(webhookSecret), webhook.at, []byte(webhook.body))
				if webhook.signature != want {
					t.Errorf("signature = %s, want %s", webhook.signature, want)
				}
				body := decode(t, webhook)
				if body.ID == "" || body.Type != tc.wantType || body.Intent.ID != intentID ||
					body.Intent.Reference != "payment-1" || body.Intent.Status != tc.wantStatus ||
					body.Intent.FailureReason != tc.wantReason {
					t.Errorf("webhook = %s, want %s of the intent", webhook.body, tc.wantType)
				}
			})
		})
	}
}

// A provider told to duplicate its webhooks sends each twice, as one event.
func TestProviderDuplicateWebhooks(t *testing.T) {
	inBubble(t, true, func(t *testing.T, f *fixture) {
		f.confirm(t, f.intent(t), "tok_success")
		synctest.Wait()

		if len(f.merchant.webhooks) != 2 {
			t.Fatalf("webhooks = %d, want 2", len(f.merchant.webhooks))
		}
		if first, second := decode(t, f.merchant.webhooks[0]), decode(t, f.merchant.webhooks[1]); first != second {
			t.Errorf("webhooks = %+v and %+v, want the same event", first, second)
		}
	})
}

// A webhook the merchant does not take is sent again, each time after twice the wait and with a fresh signature, until
// it is taken or was sent 8 times.
func TestProviderRetriesWebhooks(t *testing.T) {
	tCases := []struct {
		name     string
		refusals int
		want     []time.Duration // when each attempt comes, from the first
	}{
		{name: "taken the third time", refusals: 2, want: []time.Duration{0, time.Second, 3 * time.Second}},
		{
			name:     "never taken",
			refusals: 100,
			want: []time.Duration{
				0, time.Second, 3 * time.Second, 7 * time.Second, 15 * time.Second, 31 * time.Second,
				63 * time.Second, 127 * time.Second,
			},
		},
	}

	for _, tc := range tCases {
		t.Run(tc.name, func(t *testing.T) {
			inBubble(t, false, func(t *testing.T, f *fixture) {
				f.merchant.refusals = tc.refusals
				start := time.Now()
				f.confirm(t, f.intent(t), "tok_success")
				time.Sleep(time.Hour)
				synctest.Wait()

				if len(f.merchant.webhooks) != len(tc.want) {
					t.Fatalf("attempts = %d, want %d", len(f.merchant.webhooks), len(tc.want))
				}
				for i, webhook := range f.merchant.webhooks {
					want := fakepay.Sign([]byte(webhookSecret), start.Add(tc.want[i]), []byte(webhook.body))
					if after := webhook.at.Sub(start); after != tc.want[i] || webhook.signature != want {
						t.Errorf("attempt %d = after %v signed %s, want after %v signed %s",
							i+1, after, webhook.signature, tc.want[i], want)
					}
				}
			})
		})
	}
}
