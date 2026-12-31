package llm

import (
	"context"
	"testing"
	"time"
)

func TestRetryScheduleAndCancellation(t *testing.T) {
	for i, want := range []time.Duration{time.Second, 2 * time.Second, 4 * time.Second} {
		if got, ok := LLMRetryDelay(&NetworkError{}, i); !ok || got != want {
			t.Fatal(i, got)
		}
	}
	for _, i := range []int{-1, MaxRetries} {
		if _, ok := LLMRetryDelay(&NetworkError{}, i); ok {
			t.Fatal(i)
		}
	}
	if got, ok := LLMRetryDelay(&RateLimitError{RetryAfter: "99999999999999999999"}, 0); !ok || got != MaxDelay {
		t.Fatal(got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := WaitForLLMRetry(ctx, 0, nil); err != context.Canceled {
		t.Fatal(err)
	}
	abort := make(chan struct{})
	close(abort)
	if err := WaitForLLMRetry(t.Context(), time.Hour, abort); err != context.Canceled {
		t.Fatal(err)
	}
	if err := WaitForLLMRetry(t.Context(), 0, nil); err != nil {
		t.Fatal(err)
	}
}
