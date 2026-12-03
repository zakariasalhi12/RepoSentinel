package internal

import (
	"context"
	"fmt"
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
func ReposGrabber(ctx context.Context, username string) ([]string, error) {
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
			return reposNames, err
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
			return reposNames, err
		}
	}

	return reposNames, nil
}
