package internal

import (
	"context"
	"fmt"
	"log"
	"net/url"
	"strings"
)

const commitsPerPage = 100

type Commit struct {
	SHA    string `json:"sha"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"author"`
	} `json:"commit"`
}

// EmailGrabber collects the commit-author email addresses for a repository,
// inspecting at most maxCommits commits and following pagination as needed.
func EmailGrabber(ctx context.Context, username, repo string, maxCommits int) map[string]bool {
	if maxCommits <= 0 {
		maxCommits = 25
	}

	emails := make(map[string]bool, maxCommits)
	seen := 0

	for page := 1; seen < maxCommits; page++ {
		remaining := maxCommits - seen
		perPage := commitsPerPage
		if remaining < perPage {
			perPage = remaining
		}

		apiURL := fmt.Sprintf(
			"https://api.github.com/repos/%s/%s/commits?per_page=%d&page=%d",
			url.PathEscape(username),
			url.PathEscape(repo),
			perPage,
			page,
		)

		var commits []Commit
		if err := fetchJSON(ctx, apiURL, &commits); err != nil {
			log.Printf("[ERROR] Failed to fetch commits for %q/%q (page %d): %v", username, repo, page, err)
			break
		}
		if len(commits) == 0 {
			break
		}

		for _, commit := range commits {
			if seen >= maxCommits {
				break
			}
			seen++

			if email := commit.Commit.Author.Email; email != "" {
				if !isGitHubNoReplyEmail(email) {
					emails[email] = true
				}
			}
		}

		if len(commits) < perPage {
			break
		}
		if err := ctx.Err(); err != nil {
			break
		}
	}

	log.Printf("[INFO] Found %d unique emails in %q/%q", len(emails), username, repo)

	return emails
}

func isGitHubNoReplyEmail(email string) bool {
	return strings.HasSuffix(
		strings.ToLower(strings.TrimSpace(email)),
		"@users.noreply.github.com",
	)
}
