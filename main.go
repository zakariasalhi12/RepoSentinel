package main

import (
	"RepoSentinel/internal"
	"bufio"
	"flag"
	"fmt"
	"os"
)

func main() {
	flag.Usage = func() {
		fmt.Fprintf(os.Stderr, `RepoSentinel - GitHub username checker

Usage:
  RepoSentinel [options] <username1> <username2> ...
  RepoSentinel -f <file>

Options:
`)
		flag.PrintDefaults()

		fmt.Fprintf(os.Stderr, `
Examples:
  RepoSentinel username
  RepoSentinel user1 user2 user3
  RepoSentinel -f usernames.txt
  RepoSentinel --help
`)
	}

	file := flag.String("f", "", "Read usernames from a file")

	flag.Parse()

	if *file != "" {
		if err := executeFile(*file); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		return
	}

	if len(flag.Args()) == 0 {
		flag.Usage()
		os.Exit(1)
	}

	for _, username := range flag.Args() {
		internal.Executer(username)
	}
}

func executeFile(filename string) error {
	f, err := os.Open(filename)
	if err != nil {
		return err
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)

	for scanner.Scan() {
		username := scanner.Text()
		if username == "" {
			continue
		}

		internal.Executer(username)
	}

	return scanner.Err()
}
