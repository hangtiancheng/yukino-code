package llm

import (
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

var (
	retryAfterSecondsRe = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
	retryAfterDateRe    = regexp.MustCompile(`^[A-Za-z]{3},`)
)

func retryAfterDelay(header string, fallback time.Duration) time.Duration {
	value := strings.TrimSpace(header)
	if value == "" {
		return fallback
	}
	if retryAfterSecondsRe.MatchString(value) {
		seconds, err := strconv.ParseFloat(value, 64)
		if err != nil {
			return fallback
		}
		return time.Duration(min(seconds, MaxDelay.Seconds()) * float64(time.Second))
	}
	if retryAfterDateRe.MatchString(value) {
		if date, err := http.ParseTime(value); err == nil {
			delay := time.Until(date)
			if delay < 0 {
				delay = 0
			}
			return min(delay, MaxDelay)
		}
	}
	return fallback
}

// LLMRetryDelay reports how long to wait before retrying the given attempt.
// It returns ok=false when the error is not retryable or retries are
// exhausted.
func LLMRetryDelay(err error, attempt int) (time.Duration, bool) {
	if attempt < 0 || attempt >= MaxRetries {
		return 0, false
	}
	var rateLimit *RateLimitError
	if errors.As(err, &rateLimit) {
		return retryAfterDelay(rateLimit.RetryAfter, RateLimitBaseDelay*time.Duration(int64(1)<<attempt)), true
	}
	delay := min(BackoffBaseDelay*time.Duration(int64(1)<<attempt), MaxDelay)
	var serverErr *ServerError
	if errors.As(err, &serverErr) {
		return retryAfterDelay(serverErr.RetryAfter, delay), true
	}
	var netErr *NetworkError
	if errors.As(err, &netErr) {
		return delay, true
	}
	return 0, false
}

func WaitForLLMRetry(ctx context.Context, delay time.Duration, abort <-chan struct{}) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-abort:
		return context.Canceled
	case <-timer.C:
		return ctx.Err()
	}
}
