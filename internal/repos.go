package internal

import (
	"encoding/json"
	"net/http"
)

type Repository struct {
	Name   string `json:"name"`
	Forked bool   `json:"fork"`
}

func ReposGrabber(username string) []string {
	url := "https://api.github.com/users/" + username + "/repos?per_page=100"
	repos_names := []string{}
	resp, err := http.Get(url)
	if err != nil {
		panic(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return repos_names
	}

	var repos []Repository

	if err := json.NewDecoder(resp.Body).Decode(&repos); err != nil {
		return repos_names
	}

	for _, repo := range repos {
		if repo.Forked {
			continue
		}
		repos_names = append(repos_names, repo.Name)
	}
	return repos_names
}
