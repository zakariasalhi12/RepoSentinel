package internal

import (
	"RepoSentinel/internal/checker"
)

func Executer(username string) {
	repos := ReposGrabber(username)
	for _, repo := range repos {
		if len(EmailGrabber(username, repo)) > 0 {
			emails := EmailGrabber(username, repo)
			for email, _ := range emails {
				breaches, err := checker.CheckPawnedEmail(email)
				if err == nil && len(breaches) != 0 {
					checker.PrintBreaches(email, breaches)
				}
			}
		}
	}
}
