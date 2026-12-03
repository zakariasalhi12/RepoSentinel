package internal

import (
	"encoding/json"
	"net/http"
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
	url := "https://api.github.com/repos/" + username + "/" + repo + "/commits"
	emails := make(map[string]bool)

	resp, err := http.Get(url)
	if err != nil {
		return emails
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return emails
	}

	var commits []Commit
	if err := json.NewDecoder(resp.Body).Decode(&commits); err != nil {
		return emails
	}

	for i, commit := range commits {
		emails[commit.Commit.Author.Email] = true
		if i >= 100 {
			break
		}
	}
	return emails
}
