package internal

import (
	"context"
	"fmt"
	"log"
	"net/url"
)

const (
	reposPerPage = 100
	maxRepoPages = 10 // safety cap: at most 1000 repositories
)

type Repository struct {
	Name   string `json:"name"`
	Forked bool   `json:"fork"`
}

// ReposGrabber returns the names of the user's public, non-fork repositories,
// following GitHub pagination up to maxRepoPages.
func ReposGrabber(ctx context.Context, username string) []string {
	var reposNames []string

	for page := 1; page <= maxRepoPages; page++ {
		apiURL := fmt.Sprintf(
			"https://api.github.com/users/%s/repos?per_page=%d&page=%d",
			url.PathEscape(username),
			reposPerPage,
			page,
		)

		var repos []Repository
		if err := fetchJSON(ctx, apiURL, &repos); err != nil {
			log.Printf("[ERROR] Failed to fetch repositories for %q (page %d): %v", username, page, err)
			break
		}

		for _, repo := range repos {
			if !repo.Forked {
				reposNames = append(reposNames, repo.Name)
			}
		}

		if len(repos) < reposPerPage {
			break
		}
		if err := ctx.Err(); err != nil {
			break
		}
	}

	log.Printf("[INFO] Found %d repositories for %q", len(reposNames), username)

	return reposNames
}
