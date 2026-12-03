# RepoSentinel

RepoSentinel checks GitHub public commit metadata for author email addresses
that appear in known breach data. It includes a command-line interface and a
small local web app. Use it only for accounts and information you are
authorized to assess.

![RepoSentinel web app](./resources/example.png)

## Requirements

- Go **1.27.4** or later (as declared in `go.mod`).
- Network access to GitHub and XposedOrNot.
- An optional GitHub personal access token in `GITHUB_TOKEN` or `GH_TOKEN`.
  Authenticated GitHub requests have higher API limits.

For local development, copy `.env.example` to `.env` and replace the example
value with a GitHub token. The optional `.env` file is git-ignored; you can also
provide `GITHUB_TOKEN` or `GH_TOKEN` through your shell environment.

## Build and run the CLI

Build from the repository root:

```powershell
go build -o RepoSentinel.exe .
```

Check one or more accounts:

```powershell
go run . octocat
go run . octocat torvalds
```

Read usernames from a UTF-8 text file, one per line:

```powershell
go run . -f .\usernames.txt
```

Options:

| Option | Default | Purpose |
| --- | --- | --- |
| `-f` | — | Read usernames from a file instead of positional arguments. |
| `-commits` | `25` | Maximum commit records inspected in each repository. |
| `-workers` | `16` | Maximum concurrent repository/email operations per account (capped at 32). |
| `-rate` | `5` | Maximum request start rate, applied to GitHub and XposedOrNot. |
| `-verbose` | `false` | Print all discovered eligible email addresses to the terminal. |

Set `GITHUB_TOKEN` (or `GH_TOKEN`) in the environment to authenticate. Requests
connect directly to the configured services; RepoSentinel does not use proxies
or proxy rotation.

## Run the web app

Start the local web server:

```powershell
go run . -web
```

Open <http://127.0.0.1:8080>. The server binds to loopback by default. To use a
different address, pass `-listen`; exposing it beyond your machine is not
recommended because scan results can contain sensitive email addresses.

Enter up to 20 GitHub usernames (one per line or comma-separated) and select
between 1 and 100 commits per repository. Duplicate names are removed. The page
shows repositories found and checked, unique eligible commit-author emails,
lookup progress, breach findings, and actionable provider errors. At most two
web scans run concurrently; network requests are rate limited and retried
according to provider responses, including `Retry-After` where available.

## Architecture

- `main.go` maintains the CLI and adds the `-web` server mode.
- `internal/scanner.go` coordinates bounded repository and email workers and
  emits per-user progress/results for both interfaces.
- `internal/repos.go` retrieves public repositories with pagination and skips
  forks.
- `internal/emails.go` inspects commit-author metadata, paginating up to the
  requested commit limit, excluding `users.noreply.github.com` addresses, and
  retaining GitHub-reported author logins when available.
- `internal/http.go` configures the reusable direct GitHub HTTP client, request
  pacing, retries, and rate-limit handling.
- `internal/checker/email_checker.go` checks addresses with XposedOrNot using a
  reusable HTTP client.
- `internal/httpx/httpx.go` provides shared pacing, backoff, and
  `Retry-After` helpers.
- `internal/webapp/` contains the responsive HTML interface and streaming
  newline-delimited JSON API. It uses only Go's standard HTTP server; no
  frontend framework or client-side persistence is used.

## Limitations

- Only public repositories are examined. Forks are skipped.
- GitHub returns at most 1,000 repositories per account in this scan.
- Each repository is limited to the configured number of recent commit records;
  results are not a complete history search.
- GitHub and XposedOrNot may return incomplete data, change their APIs, or
  enforce limits. An error is shown when a lookup cannot be completed; it is
  not treated as a clean result.
- A GitHub `404` may mean that a username or repository is unavailable. Rate
  limits and service failures can interrupt a scan.
- GitHub author logins are reported from commit metadata and are not proof of
  email mailbox ownership. A login may be missing or multiple logins may be
  associated with the same address.
- Web scans are intentionally capped at 20 unique users and 100 commits per
  repository.

## Privacy and external services

RepoSentinel does not persist scan inputs, discovered addresses, or breach
findings. The web server uses `Cache-Control: no-store`; values are held in
memory while a scan runs. The browser receives aggregate email counts and
breach findings (including matching addresses), but not the complete list of
non-breached addresses. CLI `-verbose` prints all eligible addresses to the
terminal, which may retain shell history or terminal logs.

GitHub receives requests for the submitted public usernames, their public
repositories, and commit metadata. Each distinct non-empty commit-author email
that is not a GitHub `users.noreply.github.com` address is sent to
**XposedOrNot** as a breach lookup. Breach findings can identify an address and
associated breach names. Review the external providers' policies and obtain an
appropriate basis before submitting addresses. Do not try to evade provider
rate limits. Any displayed GitHub usernames are GitHub's commit-metadata
association, not verification that the account owns or controls the address.

## Tests

Run all Go tests:

```powershell
go test ./...
```

Run static analysis:

```powershell
go vet ./...
```

Tests cover scan progress/counts, email deduplication and noreply exclusion,
GitHub author-login association, sanitized rate-limit errors, username
validation, and web request-origin validation. No live provider calls are made
by the tests.

## License

This project is distributed under the MIT License. See [LICENSE](./LICENSE).
