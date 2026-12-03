# RepoSentinel

RepoSentinel is a command-line tool that reads GitHub usernames, inspects public
repositories and commit-author email addresses, and checks those addresses with
the XposedOrNot breach-check API.

Use it only for accounts and information you are authorized to assess. GitHub
and XposedOrNot are external services: follow their terms, privacy requirements,
and rate limits.

## What it does

For each supplied GitHub username, RepoSentinel:

1. Requests up to 100 of the account's public repositories and skips repositories
   marked as forks.
2. Requests commit metadata for each remaining repository and collects the
   commit author's email addresses, excluding addresses at
   `users.noreply.github.com`. Although the GitHub request asks for up to 100
   commits, the current implementation processes at most the first 25 per
   repository.
3. Deduplicates the collected addresses across the account's repositories.
4. Checks each unique address against XposedOrNot and prints breach results
   when any are returned.

This process uses public repository and commit metadata. It does not access
private repositories, and it does not authenticate to GitHub.

## Requirements

- Go **1.27.4** or later, as specified by `go.mod`.
- Network access to GitHub, XposedOrNot, and the external service currently
  used by the GitHub request transport.

## Build

From the repository directory:

```powershell
go build -o RepoSentinel.exe .
```

Alternatively, run directly with `go run`.

## Usage

Check one username:

```powershell
go run . octocat
```

Check several usernames:

```powershell
go run . octocat torvalds
```

Read usernames from a text file, one username per line:

```powershell
go run . -f .\usernames.txt
```

Blank lines in the file are ignored. The file path is resolved from the
current working directory. When `-f` is supplied, the file is used instead of
positional usernames.

Show command-line help:

```powershell
go run . -h
```

The only application option is `-f`; usernames are supplied as positional
arguments otherwise.

## Output and current limitations

- GitHub fetch helpers log repository and email counts, then the program prints
  the collected email map before checking it. Treat terminal output as
  potentially sensitive.
- No breach result is printed for an address when the API returns no breaches.
- Errors from XposedOrNot are currently ignored by the execution layer. A
  missing result therefore does **not** necessarily mean that the address was
  checked successfully.
- GitHub API failures are reported in logs, but the request helper may retry
  through its configured transport and ultimately report a generic failure.
- Repository listing is limited to the first 100 repositories; pagination is
  not implemented.
- Commit lookup considers only the first 25 commit records returned for each
  repository.
- Requests are performed concurrently internally. There is no CLI option to
  configure a request limit, so avoid large batches and stop if a provider
  reports throttling.

## Network and privacy notice

The current GitHub request helper depends on an external list of public HTTP
proxies. Public proxies are untrusted: their operators may observe connection
metadata, and the proxies may be unreliable. Do not send credentials or
sensitive data through them. This behavior is not a supported way to bypass
GitHub rate limits; use provider-approved access and respect all rate limits.

Email addresses found in commit metadata are sent to XposedOrNot for lookup.
Only assess addresses for which you have an appropriate basis to do so, and
consider the privacy implications before running the tool.

## Project layout

| Path | Purpose |
| --- | --- |
| `main.go` | Parses usernames and the `-f` file option. |
| `internal/repos.go` | Lists public repositories and excludes forks. |
| `internal/emails.go` | Reads commit author email addresses for a repository. |
| `internal/proxy.go` | Loads and uses the GitHub API request transport. |
| `internal/executer.go` | Coordinates repository processing, deduplication, and breach checks. |
| `internal/data/helpers.go` | Merges email maps. |
| `internal/checker/email_checker.go` | Calls XposedOrNot and formats breach results. |


## License

This project is distributed under the MIT License. See [LICENSE](./LICENSE).
