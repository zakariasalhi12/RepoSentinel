package checker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"RepoSentinel/internal/httpx"

	"github.com/fatih/color"
)

// ErrNotFound indicates that the address is not present in the breach database.
var ErrNotFound = errors.New("email not found in breach database")

// HTTPError describes a non-success response from XposedOrNot.
type HTTPError struct {
	StatusCode int
	Body       string
	RetryAfter time.Duration
}

func (e *HTTPError) Error() string {
	if e.Body != "" {
		return fmt.Sprintf("XposedOrNot returned HTTP %d: %s", e.StatusCode, e.Body)
	}
	return fmt.Sprintf("XposedOrNot returned HTTP %d", e.StatusCode)
}

// permanentError marks failures that retrying cannot fix.
type permanentError struct {
	err error
}

func (e *permanentError) Error() string { return e.err.Error() }
func (e *permanentError) Unwrap() error { return e.err }

type XposedOrNotResponse struct {
	Breaches json.RawMessage `json:"breaches"`
	Email    string          `json:"email"`
	Status   string          `json:"status"`
}

const (
	apiEndpoint    = "https://api.xposedornot.com/v1/check-email/"
	requestTimeout = 10 * time.Second
	maxAttempts    = 4
)

var (
	// A single client is shared by all lookups so TCP/TLS connections are
	// reused instead of being re-established for every email address.
	apiClient = &http.Client{
		Timeout: requestTimeout,
		Transport: &http.Transport{
			ForceAttemptHTTP2:   true,
			MaxIdleConns:        100,
			MaxIdleConnsPerHost: 32,
			IdleConnTimeout:     90 * time.Second,
		},
	}

	apiLimiter = httpx.NewLimiter(5)
)

// SetRate configures how many XposedOrNot requests per second may be started.
func SetRate(perSecond int) {
	apiLimiter = httpx.NewLimiter(perSecond)
}

// CheckPawnedEmail checks whether an email appears in known data breaches.
func CheckPawnedEmail(ctx context.Context, email string) ([]string, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, fmt.Errorf("email address cannot be empty")
	}

	target := apiEndpoint + url.PathEscape(email)
	var lastErr error

	for attempt := 0; attempt < maxAttempts; attempt++ {
		if err := apiLimiter.Wait(ctx); err != nil {
			return nil, err
		}

		breaches, err := checkOnce(ctx, target, email)
		if err == nil {
			return breaches, nil
		}
		if errors.Is(err, ErrNotFound) {
			return nil, err
		}

		var permanent *permanentError
		if errors.As(err, &permanent) {
			return nil, err
		}

		lastErr = err

		var httpErr *HTTPError
		if errors.As(err, &httpErr) && !retryableHTTPError(httpErr) {
			return nil, err
		}

		if attempt+1 >= maxAttempts {
			break
		}

		delay := httpx.Backoff(attempt)
		if httpErr != nil && httpErr.RetryAfter > 0 {
			delay = httpErr.RetryAfter
		}
		if err := httpx.Sleep(ctx, delay); err != nil {
			return nil, err
		}
	}

	return nil, lastErr
}

func retryableHTTPError(err *HTTPError) bool {
	if err == nil {
		return false
	}
	return httpx.RetryableStatus(err.StatusCode) ||
		(err.StatusCode == http.StatusForbidden && err.RetryAfter > 0)
}

func checkOnce(ctx context.Context, target, email string) ([]string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, &permanentError{fmt.Errorf("failed to create request: %w", err)}
	}

	req.Header.Set("Accept", "application/json")

	resp, err := apiClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to XposedOrNot: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		_, _ = io.Copy(io.Discard, resp.Body)
		return nil, fmt.Errorf("%w: %q", ErrNotFound, email)
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, &HTTPError{
			StatusCode: resp.StatusCode,
			Body:       strings.TrimSpace(string(body)),
			RetryAfter: httpx.RetryAfter(resp),
		}
	}

	var result XposedOrNotResponse

	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, &permanentError{fmt.Errorf("failed to parse API response: %w", err)}
	}
	_, _ = io.Copy(io.Discard, resp.Body)

	if strings.EqualFold(result.Status, "error") {
		return nil, fmt.Errorf("email lookup failed: %s", result.Status)
	}

	return parseBreaches(result.Breaches)
}

// parseBreaches accepts the different shapes the API has used for the
// breaches field: [[name, ...]], [name, ...], or [{"name": ...}, ...].
func parseBreaches(raw json.RawMessage) ([]string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}

	var nested [][]string
	if err := json.Unmarshal(raw, &nested); err == nil {
		if len(nested) == 0 {
			return nil, nil
		}
		return nested[0], nil
	}

	var flat []string
	if err := json.Unmarshal(raw, &flat); err == nil {
		return flat, nil
	}

	var objects []struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(raw, &objects); err == nil {
		names := make([]string, 0, len(objects))
		for _, object := range objects {
			if object.Name != "" {
				names = append(names, object.Name)
			}
		}
		return names, nil
	}

	return nil, fmt.Errorf("unrecognized breaches format: %s", truncate(string(raw), 200))
}

func truncate(value string, max int) string {
	if len(value) <= max {
		return value
	}
	return value[:max] + "..."
}

// PrintBreaches displays the email breach results in the terminal.
func PrintBreaches(email string, breaches []string, githubUsernames ...[]string) {
	title := color.New(color.FgCyan, color.Bold)
	success := color.New(color.FgGreen, color.Bold)
	warning := color.New(color.FgYellow, color.Bold)
	errorColor := color.New(color.FgRed, color.Bold)
	muted := color.New(color.FgHiBlack)

	title.Println("\n========== XPOSEDORNOT ==========")

	fmt.Printf("%s %s\n",
		color.CyanString("[+] Email:"),
		color.WhiteString(email),
	)
	var usernames []string
	if len(githubUsernames) > 0 {
		usernames = githubUsernames[0]
	}
	if len(usernames) == 0 {
		fmt.Printf("%s %s\n",
			color.CyanString("[+] GitHub username:"),
			color.WhiteString("not linked in commit metadata"),
		)
	} else {
		names := make([]string, len(usernames))
		for i, username := range usernames {
			names[i] = "@" + username
		}
		fmt.Printf("%s %s\n",
			color.CyanString("[+] GitHub username(s):"),
			color.WhiteString(strings.Join(names, ", ")),
		)
	}

	if len(breaches) == 0 {
		success.Println("[+] No breaches found!")
		title.Println("================================")
		return
	}

	fmt.Printf("%s %s\n",
		color.RedString("[!] Breaches:"),
		color.RedString("%d", len(breaches)),
	)

	fmt.Println()
	warning.Println("Compromised Services:")

	for i, breach := range breaches {
		fmt.Printf("  %s %s\n",
			color.HiBlackString("%02d.", i+1),
			errorColor.Sprint(breach),
		)
	}

	fmt.Println()
	muted.Println("--------------------------------")

	fmt.Printf("%s %s\n",
		color.YellowString("[!] Total compromised services:"),
		color.RedString("%d", len(breaches)),
	)

	title.Println("================================")
}
