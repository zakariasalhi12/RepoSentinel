package internal

import (
	"fmt"
	"log"
	"net/url"
)

type Repository struct {
	Name   string `json:"name"`
	Forked bool   `json:"fork"`
}

func ReposGrabber(username string) []string {
	reposNames := []string{}

	apiURL := fmt.Sprintf(
		"https://api.github.com/users/%s/repos?per_page=100",
		url.PathEscape(username),
	)

	var repos []Repository

	if err := fetchJSON(apiURL, &repos); err != nil {
		log.Printf("[ERROR] Failed to fetch repositories for %q: %v", username, err)
		return reposNames
	}

	for _, repo := range repos {
		if repo.Forked {
			continue
		}

		reposNames = append(reposNames, repo.Name)
	}

	log.Printf("[INFO] Found %d repositories for %q", len(reposNames), username)

	return reposNames
}
