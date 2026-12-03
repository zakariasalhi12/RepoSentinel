package internal

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"RepoSentinel/internal/checker"
)

func TestScanUserReportsProgressAndDeduplicatesEligibleEmails(t *testing.T) {
	checkedEmails := make(chan string, 3)
	backend := scanBackend{
		repositories: func(context.Context, string) ([]string, error) {
			return []string{"one", "two"}, nil
		},
		repoEmails: func(_ context.Context, _, repo string, _ int) (map[string]map[string]bool, error) {
			if repo == "one" {
				return map[string]map[string]bool{
					"a@example.com":                {"octocat": true},
					"123@users.noreply.github.com": {"octocat": true},
				}, nil
			}
			return map[string]map[string]bool{
				"a@example.com": {"torvalds": true},
				"b@example.com": {},
			}, nil
		},
		checkEmail: func(_ context.Context, email string) ([]string, error) {
			checkedEmails <- email
			if email == "a@example.com" {
				return []string{"Example Breach"}, nil
			}
			return nil, checker.ErrNotFound
		},
	}

	var events []ScanProgress
	result := scanUser(context.Background(), "sample", ScanOptions{Commits: 10, Workers: 2}, func(p ScanProgress) {
		events = append(events, p)
	}, backend)

	if result.RepositoriesFound != 2 || result.RepositoriesChecked != 2 {
		t.Fatalf("repository counts = %d found, %d checked; want 2 and 2", result.RepositoriesFound, result.RepositoriesChecked)
	}
	if result.EmailsFound != 2 || result.EmailsChecked != 2 {
		t.Fatalf("email counts = %d found, %d checked; want 2 and 2", result.EmailsFound, result.EmailsChecked)
	}
	if len(result.Findings) != 1 || result.Findings[0].Email != "a@example.com" {
		t.Fatalf("findings = %#v; want one finding for a@example.com", result.Findings)
	}
	if got, want := strings.Join(result.Findings[0].GitHubUsernames, ","), "octocat,torvalds"; got != want {
		t.Fatalf("GitHub usernames = %q; want %q", got, want)
	}
	if len(result.Errors) != 0 {
		t.Fatalf("unexpected errors: %#v", result.Errors)
	}
	close(checkedEmails)
	for email := range checkedEmails {
		if email == "123@users.noreply.github.com" {
			t.Fatal("GitHub noreply address was checked")
		}
	}
	if len(events) == 0 || events[len(events)-1].Stage != "complete" {
		t.Fatal("expected a final complete progress event")
	}
}

func TestScanResultDoesNotSerializeNonBreachEmails(t *testing.T) {
	result := ScanResult{
		EmailAddresses: []string{"private@example.com"},
		Findings:       []BreachFinding{},
		Errors:         []string{},
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "private@example.com") {
		t.Fatalf("serialized result exposed a non-breach address: %s", encoded)
	}
}

func TestScanUserSanitizesRateLimitErrors(t *testing.T) {
	backend := scanBackend{
		repositories: func(context.Context, string) ([]string, error) { return []string{"one"}, nil },
		repoEmails: func(context.Context, string, string, int) (map[string]map[string]bool, error) {
			return map[string]map[string]bool{"private@example.com": {}}, nil
		},
		checkEmail: func(context.Context, string) ([]string, error) {
			return nil, &checker.HTTPError{StatusCode: 429, Body: "private details"}
		},
	}

	result := scanUser(context.Background(), "sample", ScanOptions{Workers: 1}, nil, backend)
	if len(result.Errors) != 1 {
		t.Fatalf("got %d errors, want 1", len(result.Errors))
	}
	if result.Errors[0] != "XposedOrNot lookup failed for one address: XposedOrNot rate limit reached. Wait before retrying; do not increase request volume." {
		t.Fatalf("unexpected error message: %q", result.Errors[0])
	}
	if strings.Contains(result.Errors[0], "private@example.com") || strings.Contains(result.Errors[0], "private details") {
		t.Fatalf("error exposed sensitive details: %q", result.Errors[0])
	}
}
