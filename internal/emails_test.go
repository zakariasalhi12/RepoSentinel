package internal

import (
	"encoding/json"
	"testing"
)

func TestCommitDecodesGitHubAuthorLogin(t *testing.T) {
	const payload = `{
		"sha": "abc123",
		"author": {"login": "octocat"},
		"commit": {
			"author": {"name": "Octo Cat", "email": "octo@example.com"}
		}
	}`

	var commit Commit
	if err := json.Unmarshal([]byte(payload), &commit); err != nil {
		t.Fatal(err)
	}
	if commit.Author == nil || commit.Author.Login != "octocat" {
		t.Fatalf("commit author = %#v; want GitHub login octocat", commit.Author)
	}
	if commit.Commit.Author.Email != "octo@example.com" {
		t.Fatalf("commit author email = %q; want octo@example.com", commit.Commit.Author.Email)
	}
}
