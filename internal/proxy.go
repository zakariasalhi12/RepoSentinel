package internal

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"RepoSentinel/internal/httpx"
)

const (
	defaultHTTPTimeout = 30 * time.Second
	maxFetchAttempts   = 4
	githubRate         = 5 // requests per second
)

// HTTPError describes a non-success response from the GitHub API.
type HTTPError struct {
	StatusCode int
	URL        string
	Body       string
	RetryAfter time.Duration
}

func (e *HTTPError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("HTTP %d from %s: %s", e.StatusCode, e.URL, e.Body)
	}
	return fmt.Sprintf("HTTP %d from %s", e.StatusCode, e.URL)
}

func (e *HTTPError) retryable() bool {
	return httpx.RetryableStatus(e.StatusCode) ||
		(e.StatusCode == http.StatusForbidden && e.RetryAfter > 0)
}

// permanentError marks failures that retrying cannot fix (e.g. a malformed
// request or a response body that cannot be decoded).
type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

var (
	clientOnce    sync.Once
	sharedClient  *http.Client
	githubToken   string
	customProxy   *url.URL
	githubLimiter = httpx.NewLimiter(githubRate)
)

// ConfigureHTTP sets the optional GitHub token used for authentication.
func ConfigureHTTP(token string) {
	githubToken = strings.TrimSpace(token)
}

// ConfigureProxy sets an explicit proxy for outbound requests. When empty,
// the standard HTTPS_PROXY/HTTP_PROXY/NO_PROXY environment variables are used.
func ConfigureProxy(raw string) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		customProxy = nil
		return nil
	}

	parsed, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid proxy URL: %w", err)
	}
	if parsed.Scheme == "" || parsed.Host == "" {
		return fmt.Errorf("invalid proxy URL %q: scheme and host are required", raw)
	}

	customProxy = parsed
	return nil
}

// SetGitHubRate sets how many GitHub requests per second may be started.
func SetGitHubRate(perSecond int) {
	githubLimiter = httpx.NewLimiter(perSecond)
}

func client() *http.Client {
	clientOnce.Do(func() {
		transport := &http.Transport{
			Proxy: func(req *http.Request) (*url.URL, error) {
				if customProxy != nil {
					return customProxy, nil
				}
				return http.ProxyFromEnvironment(req)
			},
			ForceAttemptHTTP2:     true,
			MaxIdleConns:          100,
			MaxIdleConnsPerHost:   32,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   10 * time.Second,
			ResponseHeaderTimeout: 20 * time.Second,
		}

		sharedClient = &http.Client{
			Transport: transport,
			Timeout:   defaultHTTPTimeout,
		}
	})

	return sharedClient
}

// fetchJSON performs a GET against the GitHub API and decodes the response
// into result. It retries transport failures and rate-limit/server errors with
// backoff, and never retries permanent failures such as decode errors.
func fetchJSON(ctx context.Context, targetURL string, result any) error {
	var lastErr error

	for attempt := 0; attempt < maxFetchAttempts; attempt++ {
		if err := githubLimiter.Wait(ctx); err != nil {
			return err
		}

		lastErr = fetchOnce(ctx, targetURL, result)
		if lastErr == nil {
			return nil
		}

		var permanent *permanentError
		if errors.As(lastErr, &permanent) {
			return lastErr
		}

		if attempt+1 >= maxFetchAttempts {
			break
		}

		delay := httpx.Backoff(attempt)

		var httpErr *HTTPError
		if errors.As(lastErr, &httpErr) {
			if !httpErr.retryable() {
				return lastErr
			}
			if httpErr.RetryAfter > 0 {
				delay = httpx.ClampRetryAfter(httpErr.RetryAfter)
			}
		}

		if err := httpx.Sleep(ctx, delay); err != nil {
			return err
		}
	}

	return lastErr
}

func fetchOnce(ctx context.Context, targetURL string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return &permanentError{err}
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "RepoSentinel")
	if githubToken != "" {
		req.Header.Set("Authorization", "Bearer "+githubToken)
	}

	resp, err := client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return &HTTPError{
			StatusCode: resp.StatusCode,
			URL:        targetURL,
			Body:       strings.TrimSpace(string(body)),
			RetryAfter: httpx.RetryAfter(resp),
		}
	}

	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		return &permanentError{fmt.Errorf("decoding response from %s: %w", targetURL, err)}
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}
