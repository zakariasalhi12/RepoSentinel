package internal

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync"

	"RepoSentinel/internal/checker"
)

const (
	defaultScanWorkers = 4
	maxScanWorkers     = 32
)

type ScanOptions struct {
	Commits int
	Workers int
}

// Options preserves the original CLI execution options.
type Options struct {
	Commits int
	Workers int
	Verbose bool
}

type BreachFinding struct {
	Email           string   `json:"email"`
	GitHubUsernames []string `json:"githubUsernames,omitempty"`
	Breaches        []string `json:"breaches"`
}

type ScanProgress struct {
	Username            string         `json:"username"`
	Stage               string         `json:"stage"`
	RepositoriesFound   int            `json:"repositoriesFound"`
	RepositoriesChecked int            `json:"repositoriesChecked"`
	EmailsFound         int            `json:"emailsFound"`
	EmailsChecked       int            `json:"emailsChecked"`
	EmailsTotal         int            `json:"emailsTotal"`
	Finding             *BreachFinding `json:"finding,omitempty"`
	Error               string         `json:"error,omitempty"`
}

type ScanResult struct {
	Username            string          `json:"username"`
	RepositoriesFound   int             `json:"repositoriesFound"`
	RepositoriesChecked int             `json:"repositoriesChecked"`
	EmailsFound         int             `json:"emailsFound"`
	EmailsChecked       int             `json:"emailsChecked"`
	Findings            []BreachFinding `json:"findings"`
	Errors              []string        `json:"errors"`
	EmailAddresses      []string        `json:"-"`
}

type scanBackend struct {
	repositories func(context.Context, string) ([]string, error)
	repoEmails   func(context.Context, string, string, int) (map[string]map[string]bool, error)
	checkEmail   func(context.Context, string) ([]string, error)
}

var defaultScanBackend = scanBackend{
	repositories: ReposGrabber,
	repoEmails:   EmailGrabber,
	checkEmail:   checker.CheckPawnedEmail,
}

// ScanUser scans one public GitHub account and reports progress without
// exposing discovered addresses except when they are part of breach findings.
func ScanUser(ctx context.Context, username string, opts ScanOptions, report func(ScanProgress)) ScanResult {
	return scanUser(ctx, username, opts, report, defaultScanBackend)
}

func scanUser(ctx context.Context, username string, opts ScanOptions, report func(ScanProgress), backend scanBackend) ScanResult {
	if opts.Commits <= 0 {
		opts.Commits = 25
	}
	if opts.Workers <= 0 {
		opts.Workers = defaultScanWorkers
	}
	if opts.Workers > maxScanWorkers {
		opts.Workers = maxScanWorkers
	}

	result := ScanResult{
		Username: username,
		Findings: make([]BreachFinding, 0),
		Errors:   make([]string, 0),
	}
	emit := func(stage string, finding *BreachFinding, message string) {
		if report == nil {
			return
		}
		report(ScanProgress{
			Username:            username,
			Stage:               stage,
			RepositoriesFound:   result.RepositoriesFound,
			RepositoriesChecked: result.RepositoriesChecked,
			EmailsFound:         result.EmailsFound,
			EmailsChecked:       result.EmailsChecked,
			EmailsTotal:         result.EmailsFound,
			Finding:             finding,
			Error:               message,
		})
	}

	repositories, err := backend.repositories(ctx, username)
	if err != nil {
		result.Errors = append(result.Errors, "GitHub repository lookup failed: "+serviceError("GitHub", err))
		if len(repositories) == 0 {
			emit("complete", nil, "")
			return result
		}
	}
	result.RepositoriesFound = len(repositories)
	emit("repositories", nil, "")

	emails := make(map[string]map[string]bool)
	repoResults := make(chan repoScanResult, opts.Workers)
	repoJobs := make(chan string)
	var repoWG sync.WaitGroup
	workerCount := min(opts.Workers, len(repositories))
	for range workerCount {
		repoWG.Add(1)
		go func() {
			defer repoWG.Done()
			for repo := range repoJobs {
				found, scanErr := backend.repoEmails(ctx, username, repo, opts.Commits)
				repoResults <- repoScanResult{repo: repo, emails: found, err: scanErr}
			}
		}()
	}
	go func() {
		for _, repo := range repositories {
			select {
			case repoJobs <- repo:
			case <-ctx.Done():
				break
			}
			if ctx.Err() != nil {
				break
			}
		}
		close(repoJobs)
		repoWG.Wait()
		close(repoResults)
	}()

	for repoResult := range repoResults {
		result.RepositoriesChecked++
		if repoResult.err != nil {
			result.Errors = append(result.Errors, "Repository "+repoResult.repo+": "+serviceError("GitHub commit lookup", repoResult.err))
		}
		for email, usernames := range repoResult.emails {
			email = strings.TrimSpace(email)
			if email != "" && !isGitHubNoReplyEmail(email) {
				if emails[email] == nil {
					emails[email] = make(map[string]bool)
				}
				for username := range usernames {
					if username = strings.TrimSpace(username); username != "" {
						emails[email][username] = true
					}
				}
			}
		}
		result.EmailsFound = len(emails)
		emit("commits", nil, "")
	}

	if ctx.Err() != nil {
		result.Errors = append(result.Errors, "Scan canceled before all repositories were checked.")
		emit("complete", nil, "")
		return result
	}

	result.EmailAddresses = make([]string, 0, len(emails))
	for email := range emails {
		result.EmailAddresses = append(result.EmailAddresses, email)
	}
	sort.Strings(result.EmailAddresses)
	if result.EmailsFound == 0 {
		emit("complete", nil, "")
		return result
	}

	emailJobs := make(chan emailScanJob)
	emailResults := make(chan emailScanResult, opts.Workers)
	var emailWG sync.WaitGroup
	workerCount = min(opts.Workers, len(result.EmailAddresses))
	for range workerCount {
		emailWG.Add(1)
		go func() {
			defer emailWG.Done()
			for job := range emailJobs {
				breaches, checkErr := backend.checkEmail(ctx, job.email)
				emailResults <- emailScanResult{
					email:           job.email,
					githubUsernames: job.githubUsernames,
					breaches:        breaches,
					err:             checkErr,
				}
			}
		}()
	}
	go func() {
		for _, email := range result.EmailAddresses {
			usernames := make([]string, 0, len(emails[email]))
			for username := range emails[email] {
				usernames = append(usernames, username)
			}
			sort.Strings(usernames)
			select {
			case emailJobs <- emailScanJob{email: email, githubUsernames: usernames}:
			case <-ctx.Done():
				break
			}
			if ctx.Err() != nil {
				break
			}
		}
		close(emailJobs)
		emailWG.Wait()
		close(emailResults)
	}()

	for checked := range emailResults {
		result.EmailsChecked++
		if checked.err != nil && !errors.Is(checked.err, checker.ErrNotFound) {
			message := "XposedOrNot lookup failed for one address: " + serviceError("XposedOrNot", checked.err)
			result.Errors = append(result.Errors, message)
			emit("lookup", nil, message)
			continue
		}
		if len(checked.breaches) > 0 {
			finding := BreachFinding{
				Email:           checked.email,
				GitHubUsernames: checked.githubUsernames,
				Breaches:        checked.breaches,
			}
			result.Findings = append(result.Findings, finding)
			emit("lookup", &finding, "")
			continue
		}
		emit("lookup", nil, "")
	}

	sort.Slice(result.Findings, func(i, j int) bool {
		return result.Findings[i].Email < result.Findings[j].Email
	})
	emit("complete", nil, "")
	return result
}

type repoScanResult struct {
	repo   string
	emails map[string]map[string]bool
	err    error
}

type emailScanResult struct {
	email           string
	githubUsernames []string
	breaches        []string
	err             error
}

type emailScanJob struct {
	email           string
	githubUsernames []string
}

func serviceError(provider string, err error) string {
	var githubErr *HTTPError
	if errors.As(err, &githubErr) {
		return serviceHTTPError(provider, githubErr.StatusCode, githubErr.RetryAfter > 0)
	}
	var xonErr *checker.HTTPError
	if errors.As(err, &xonErr) {
		return serviceHTTPError(provider, xonErr.StatusCode, xonErr.RetryAfter > 0)
	}
	if errors.Is(err, context.Canceled) {
		return "Scan canceled."
	}
	return provider + " request failed. Check your network connection and try again."
}

func serviceHTTPError(provider string, status int, retryAfter bool) string {
	switch status {
	case http.StatusUnauthorized:
		if provider == "GitHub" {
			return "GitHub authentication failed. Configure a valid GITHUB_TOKEN or GH_TOKEN."
		}
		return provider + " rejected the lookup. Check the service requirements and try again later."
	case http.StatusForbidden, http.StatusTooManyRequests:
		if status == http.StatusTooManyRequests || retryAfter {
			return provider + " rate limit reached. Wait before retrying; do not increase request volume."
		}
		return provider + " denied the request. Check account access and service requirements."
	case http.StatusNotFound:
		if provider == "GitHub" {
			return "GitHub user or repository was not found."
		}
		return "XposedOrNot did not return a result for this lookup."
	default:
		if status >= 500 {
			return provider + " is temporarily unavailable. Retry later."
		}
		return provider + " returned an unexpected response (HTTP " + strconv.Itoa(status) + ")."
	}
}
