package internal

import "fmt"

func Executer(username string) {
	repos := ReposGrabber(username)
	for _, repo := range repos {
		if len(EmailGrabber(username, repo)) > 0 {
			fmt.Println(EmailGrabber(username, repo))
		}
	}
}
