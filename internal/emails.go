package internal

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

const commitsPerPage = 100

type Commit struct {
	SHA    string      `json:"sha"`
	Author *GitHubUser `json:"author"`
	Commit struct {
		Message string `json:"message"`
		Author  struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"author"`
	} `json:"commit"`
}

type GitHubUser struct {
	Login string `json:"login"`
}

// EmailGrabber collects the commit-author email addresses for a repository,
// inspecting at most maxCommits commits and following pagination as needed.
func EmailGrabber(ctx context.Context, username, repo string, maxCommits int) (map[string]map[string]bool, error) {
	if maxCommits <= 0 {
		maxCommits = 25
	}

	emails := make(map[string]map[string]bool, maxCommits)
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
			return emails, err
		}
		if len(commits) == 0 {
			break
		}

		for _, commit := range commits {
			if seen >= maxCommits {
				break
			}
			seen++

			email := strings.TrimSpace(commit.Commit.Author.Email)
			if email == "" || isGitHubNoReplyEmail(email) {
				continue
			}
			if emails[email] == nil {
				emails[email] = make(map[string]bool)
			}
			if commit.Author != nil {
				if login := strings.TrimSpace(commit.Author.Login); login != "" {
					emails[email][login] = true
				}
			}
		}

		if len(commits) < perPage {
			break
		}
		if err := ctx.Err(); err != nil {
			return emails, err
		}
	}

	return emails, nil
}

func isGitHubNoReplyEmail(email string) bool {
	return strings.HasSuffix(
		strings.ToLower(strings.TrimSpace(email)),
		"@users.noreply.github.com",
	)
}
