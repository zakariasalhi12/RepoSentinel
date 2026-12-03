package internal

import (
	"RepoSentinel/internal/checker"
	"RepoSentinel/internal/data"
	"fmt"
	"sync"
)

func Executer(username string, wg *sync.WaitGroup, mu *sync.Mutex) {
	repos := ReposGrabber(username)
	results := make(map[string]bool)
	for _, repo := range repos {
		wg.Add(1)
		go func() {
			defer wg.Done()
			emails := EmailGrabber(username, repo)
			mu.Lock()
			defer mu.Unlock()
			results = data.MergeMaps(results, emails)
		}()
	}
	wg.Wait()
	fmt.Println("Checking Emails")
	fmt.Println(results)
	if len(results) > 0 {
		for email, _ := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				breaches, err := checker.CheckPawnedEmail(email)
				if err == nil && len(breaches) > 0 {
					checker.PrintBreaches(email, breaches)
				}
			}()
		}
		fmt.Println("Checking Emails Done")
		wg.Wait()
		fmt.Println("Done")
	}
}
