package httpx

import (
	"net/http/httptest"
	"testing"
	"time"
)

func TestRetryAfterPreservesLongServerDelay(t *testing.T) {
	response := httptest.NewRecorder()
	response.Header().Set("Retry-After", "600")

	delay := RetryAfter(response.Result())
	if delay != 10*time.Minute {
		t.Fatalf("RetryAfter() = %v, want 10m", delay)
	}
}
