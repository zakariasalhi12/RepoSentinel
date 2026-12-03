package internal

import (
	"context"
	"fmt"

	"RepoSentinel/internal/checker"
)

// Executer preserves the CLI's single-user entry point.
func Executer(ctx context.Context, username string, opts Options) {
	result := ScanUser(ctx, username, ScanOptions{
		Commits: opts.Commits,
		Workers: opts.Workers,
	}, nil)
	fmt.Printf("Found %d unique email addresses for %s\n", result.EmailsFound, username)
	if opts.Verbose {
		fmt.Printf("Checking Emails\n%v\n", result.EmailAddresses)
	}
	for _, finding := range result.Findings {
		checker.PrintBreaches(finding.Email, finding.Breaches, finding.GitHubUsernames)
	}
	for _, scanErr := range result.Errors {
		fmt.Printf("[ERROR] %s: %s\n", username, scanErr)
	}
	fmt.Println("Checking Emails Done")
	fmt.Println("Done")
}
