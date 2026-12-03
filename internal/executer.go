package internal

import (
	"context"
	"errors"
	"fmt"
	"log"
	"sync"

	"RepoSentinel/internal/checker"
)

// Options controls how a username is processed.
type Options struct {
	Commits int  // maximum commits to inspect per repository
	Workers int  // maximum concurrent network operations
	Verbose bool // print every discovered email address
}

type breachResult struct {
	email    string
	breaches []string
}

// Executer processes a single username: it collects the author emails from
// that user's non-fork repositories and checks each unique address against
// XposedOrNot. All synchronization is local so usernames can be processed
// concurrently by the caller.
func Executer(ctx context.Context, username string, opts Options) {
	if opts.Commits <= 0 {
		opts.Commits = 25
	}
	if opts.Workers <= 0 {
		opts.Workers = 16
	}

	repos := ReposGrabber(ctx, username)

	results := make(map[string]bool)
	sem := make(chan struct{}, opts.Workers)
	var wg sync.WaitGroup
	var mu sync.Mutex

	for _, repo := range repos {
		wg.Add(1)
		go func(repo string) {
			defer wg.Done()

			if err := acquire(ctx, sem); err != nil {
				return
			}
			defer release(sem)

			emails := EmailGrabber(ctx, username, repo, opts.Commits)

			mu.Lock()
			for email := range emails {
				results[email] = true
			}
			mu.Unlock()
		}(repo)
	}
	wg.Wait()

	if ctx.Err() != nil {
		return
	}

	if opts.Verbose {
		fmt.Println("Checking Emails")
		fmt.Println(results)
	} else {
		fmt.Printf("Found %d unique email addresses for %s\n", len(results), username)
	}

	if len(results) == 0 {
		return
	}

	emails := make([]string, 0, len(results))
	for email := range results {
		emails = append(emails, email)
	}

	resultsCh := make(chan breachResult, len(emails))
	for _, email := range emails {
		wg.Add(1)
		go func(email string) {
			defer wg.Done()

			if err := acquire(ctx, sem); err != nil {
				return
			}
			defer release(sem)

			breaches, err := checker.CheckPawnedEmail(ctx, email)
			if err != nil {
				if errors.Is(err, checker.ErrNotFound) {
					log.Printf("[INFO] %q was not found in the breach database", email)
				} else {
					log.Printf("[ERROR] breach check failed for %q: %v", email, err)
				}
				return
			}

			if len(breaches) > 0 {
				resultsCh <- breachResult{email: email, breaches: breaches}
			}
		}(email)
	}
	wg.Wait()
	close(resultsCh)

	fmt.Println("Checking Emails Done")
	for result := range resultsCh {
		checker.PrintBreaches(result.email, result.breaches)
	}
	fmt.Println("Done")
}

func acquire(ctx context.Context, sem chan struct{}) error {
	select {
	case sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func release(sem chan struct{}) {
	<-sem
}
