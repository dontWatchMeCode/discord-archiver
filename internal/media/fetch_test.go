package media

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRunPendingDownloadsStopsOnContextCancel(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	processed := 0
	stats, err := runPendingDownloads(ctx, []int{1, 2, 3}, 0, func(item int) error {
		processed++
		cancel()
		return nil
	}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled error, got %v", err)
	}
	if processed != 1 {
		t.Fatalf("expected one item to be processed before cancellation, got %d", processed)
	}
	if stats.Downloaded != 1 {
		t.Fatalf("expected one successful download before cancellation, got %d", stats.Downloaded)
	}
	if stats.Total != 3 {
		t.Fatalf("expected total to stay 3, got %d", stats.Total)
	}
}

func TestSleepContextReturnsPromptlyOnCancel(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	start := time.Now()
	cancel()

	err := sleepContext(ctx, 5*time.Second)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context canceled error, got %v", err)
	}
	if time.Since(start) > 500*time.Millisecond {
		t.Fatalf("expected canceled sleep to return quickly")
	}
}
