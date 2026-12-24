package service

import (
	"context"
	"log/slog"
	"time"
)

// Expiring cancels held payments whose time has run out.
type Expiring interface {
	Expire(ctx context.Context, now time.Time) (ids []string, err error)
}

// ExpireEvery keeps cancelling payments that nobody decided on in time, until ctx ends. Run it in a goroutine of its own.
func ExpireEvery(ctx context.Context, interval time.Duration, waiting Expiring) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			expire(ctx, now, waiting)
		}
	}
}

func expire(ctx context.Context, now time.Time, waiting Expiring) {
	cancelled, err := waiting.Expire(ctx, now)
	if err != nil {
		slog.WarnContext(ctx, "cannot cancel late payments, trying again next time", "error", err)
		return
	}
	for _, id := range cancelled {
		slog.InfoContext(ctx, "held payment cancelled, nobody decided in time", "payment", id)
	}
}
