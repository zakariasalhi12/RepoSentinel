package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"sync"

	"RepoSentinel/internal"
	"RepoSentinel/internal/checker"
	"RepoSentinel/internal/webapp"

	"github.com/joho/godotenv"
)

// Limit concurrent username workers so a large batch cannot overwhelm the
// external services (or spawn an unbounded number of HTTP requests).
const defaultUsernameWorkers = 4

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `RepoSentinel - GitHub username checker

Usage:
  RepoSentinel [options] <username1> <username2> ...
  RepoSentinel -f <file>
  RepoSentinel -web

Environment:
  GITHUB_TOKEN   Optional GitHub token (also GH_TOKEN) to raise the API rate limit.

Options:
`)
		flag.PrintDefaults()

		fmt.Fprintf(os.Stderr, `
Examples:
  RepoSentinel username
  RepoSentinel user1 user2 user3
  RepoSentinel -f usernames.txt
  RepoSentinel -web
  RepoSentinel --help
`)
	}

	file := flag.String("f", "", "Read usernames from a file")
	webMode := flag.Bool("web", false, "Run the local web application")
	listen := flag.String("listen", "127.0.0.1:8080", "Address for the web application")
	commits := flag.Int("commits", 25, "Maximum commits to inspect per repository")
	workers := flag.Int("workers", 16, "Maximum concurrent network requests per username")
	rate := flag.Int("rate", 5, "Maximum API requests per second")
	verbose := flag.Bool("verbose", false, "Print every discovered email address")

	flag.Parse()

	if *commits <= 0 || *workers <= 0 || *rate <= 0 {
		fmt.Fprintln(os.Stderr, "Error: -commits, -workers and -rate must be greater than zero")
		os.Exit(1)
	}
	if err := godotenv.Load(); err != nil && !os.IsNotExist(err) {
		fmt.Fprintf(os.Stderr, "Warning: could not load .env: %v\n", err)
	}
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		token = os.Getenv("GH_TOKEN")
	}
	internal.ConfigureHTTP(token)
	internal.SetGitHubRate(*rate)
	checker.SetRate(*rate)

	if *webMode {
		fmt.Printf("RepoSentinel web app listening at http://%s\n", *listen)
		if err := webapp.ListenAndServe(*listen); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}

	usernames, err := collectUsernames(*file, flag.Args())
	if err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}

	usernames = dedupe(usernames)
	if len(usernames) == 0 {
		flag.Usage()
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	opts := internal.Options{
		Commits: *commits,
		Workers: *workers,
		Verbose: *verbose,
	}

	run(ctx, usernames, opts)
}

// collectUsernames reads usernames from the given file when set, otherwise it
// uses the positional arguments. Blank entries are ignored in both cases.
func collectUsernames(filename string, args []string) ([]string, error) {
	if filename != "" {
		return readUsernames(filename)
	}

	usernames := make([]string, 0, len(args))
	for _, username := range args {
		if username = strings.TrimSpace(username); username != "" {
			usernames = append(usernames, username)
		}
	}

	return usernames, nil
}

func readUsernames(filename string) ([]string, error) {
	f, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	usernames := make([]string, 0)
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		if username := strings.TrimSpace(scanner.Text()); username != "" {
			usernames = append(usernames, username)
		}
	}

	if err := scanner.Err(); err != nil {
		return nil, err
	}

	return usernames, nil
}

func dedupe(usernames []string) []string {
	seen := make(map[string]struct{}, len(usernames))
	unique := make([]string, 0, len(usernames))

	for _, username := range usernames {
		if _, ok := seen[username]; ok {
			continue
		}
		seen[username] = struct{}{}
		unique = append(unique, username)
	}

	return unique
}

// run processes usernames concurrently with a bounded number of workers.
func run(ctx context.Context, usernames []string, opts internal.Options) {
	workers := defaultUsernameWorkers
	if len(usernames) < workers {
		workers = len(usernames)
	}

	jobs := make(chan string)
	var wg sync.WaitGroup
	wg.Add(workers)

	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			for {
				select {
				case username, ok := <-jobs:
					if !ok {
						return
					}
					result := internal.ScanUser(ctx, username, internal.ScanOptions{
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
				case <-ctx.Done():
					return
				}
			}
		}()
	}

	for _, username := range usernames {
		select {
		case jobs <- username:
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return
		}
	}
	close(jobs)

	wg.Wait()
}
