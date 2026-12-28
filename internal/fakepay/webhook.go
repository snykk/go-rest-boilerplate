package fakepay

import (
	"context"
	"encoding/json"
	"log/slog"
	"sync"
	"time"

	"github.com/snykk/go-rest-boilerplate/internal/platform/id"
)

// The types of the webhooks.
const (
	typeSucceeded = "payment_intent.succeeded"
	typeFailed    = "payment_intent.payment_failed"
)

const (
	// maxWebhooks is the most webhooks that wait for Run to take them.
	maxWebhooks = 1000
	// maxAttempts is the most times a webhook is sent until the merchant takes it.
	maxAttempts = 8
	// firstBackoff is the wait after the first attempt; it doubles after each one more.
	firstBackoff = time.Second
)

// webhook is what the provider tells the merchant about an intent.
type webhook struct {
	// ID identifies the event: a merchant that sees it again ignores it.
	ID     string `json:"id"`
	Type   string `json:"type"`
	Intent intent `json:"intent"`

	delay time.Duration
}

// announce queues the webhook of a confirmed intent, to be sent after Config.WebhookDelay when delayed.
func (p *Provider) announce(confirmed intent, delayed bool) {
	event := webhook{ID: "evt_" + id.New(), Type: typeSucceeded, Intent: confirmed}
	if confirmed.Status == statusFailed {
		event.Type = typeFailed
	}
	if delayed {
		event.delay = p.config.WebhookDelay
	}

	select {
	case p.webhooks <- event:
	default:
		p.log.Warn("webhook dropped, too many wait", slog.String("event_id", event.ID))
	}
}

// Run sends the webhooks of the intents confirmed until ctx ends, then returns nil; it is a lifecycle component. Each
// is sent at most 8 times until the merchant answers 2xx, a second after the first time and twice as long after each
// time more, and signed anew each time. Those not taken when ctx ends are never sent.
func (p *Provider) Run(ctx context.Context) error {
	var sending sync.WaitGroup
	defer sending.Wait()
	for {
		select {
		case <-ctx.Done():
			return nil
		case event := <-p.webhooks:
			sending.Go(func() { p.send(ctx, event) })
		}
	}
}

// send waits for event's delay and delivers it, twice when Config.DuplicateWebhooks says so.
func (p *Provider) send(ctx context.Context, event webhook) {
	body, err := json.Marshal(event)
	if err != nil {
		p.log.ErrorContext(ctx, "webhook not encoded", slog.String("error", err.Error()))
		return
	}

	if !wait(ctx, event.delay) {
		return
	}
	p.deliver(ctx, event.ID, body)
	if p.config.DuplicateWebhooks {
		p.deliver(ctx, event.ID, body)
	}
}

// deliver sends body until the merchant takes it, the attempts are used up or ctx ends.
func (p *Provider) deliver(ctx context.Context, eventID string, body []byte) {
	backoff := firstBackoff
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		signature := Sign([]byte(p.config.WebhookSecret.Reveal()), time.Now(), body)
		err := p.sender.Send(ctx, p.config.WebhookURL, body, signature)
		if err == nil {
			p.log.InfoContext(ctx, "webhook sent", slog.String("event_id", eventID), slog.Int("attempt", attempt))
			return
		}
		p.log.WarnContext(ctx, "webhook not taken", slog.String("event_id", eventID), slog.Int("attempt", attempt),
			slog.String("error", err.Error()))
		if attempt < maxAttempts && !wait(ctx, backoff) {
			return
		}
		backoff *= 2
	}
}

// wait waits for duration, and reports whether it did before ctx ended.
func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
