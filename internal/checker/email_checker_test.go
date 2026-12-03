package checker

import (
	"net/http"
	"testing"
	"time"
)

func TestRetryableHTTPErrorHonorsRetryAfterOnForbidden(t *testing.T) {
	tests := []struct {
		name string
		err  *HTTPError
		want bool
	}{
		{name: "rate limited", err: &HTTPError{StatusCode: http.StatusTooManyRequests}, want: true},
		{name: "forbidden with retry after", err: &HTTPError{StatusCode: http.StatusForbidden, RetryAfter: time.Second}, want: true},
		{name: "forbidden without retry after", err: &HTTPError{StatusCode: http.StatusForbidden}, want: false},
		{name: "nil", err: nil, want: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := retryableHTTPError(test.err); got != test.want {
				t.Fatalf("retryableHTTPError() = %v, want %v", got, test.want)
			}
		})
	}
}
