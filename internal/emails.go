package internal

import (
	"fmt"
	"log"
	"net/url"
	"strings"
)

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

func EmailGrabber(username string, repo string) map[string]bool {
	emails := make(map[string]bool)

	apiURL := fmt.Sprintf(
		"https://api.github.com/repos/%s/%s/commits?per_page=100",
		url.PathEscape(username),
		url.PathEscape(repo),
	)

	var commits []Commit

	if err := fetchJSON(apiURL, &commits); err != nil {
		log.Printf("[ERROR] Failed to fetch commits for %q/%q: %v", username, repo, err)
		return emails
	}

	for i, commit := range commits {
		if i >= 25 {
			break
		}
		email := commit.Commit.Author.Email
		if email != "" && !isGitHubNoReplyEmail(email) {
			emails[email] = true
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
