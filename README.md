# RepoSentinel

RepoSentinel is a command-line tool that reads GitHub usernames, inspects public
repositories and commit-author email addresses, and checks those addresses with
the XposedOrNot breach-check API.

Use it only for accounts and information you are authorized to assess. GitHub
and XposedOrNot are external services: follow their terms, privacy requirements,
and rate limits.

## What it does

For each supplied GitHub username, RepoSentinel:

1. Requests the account's public repositories (paginated, up to 1,000) and skips
   repositories marked as forks.
2. Requests commit metadata for each remaining repository and collects the
   commit author's email addresses. By default at most the first 25 commits per
   repository are inspected; use `-commits` to change the limit (pagination is
   used when it exceeds 100).
3. Deduplicates the collected addresses across the account's repositories.
4. Checks each unique address against XposedOrNot and prints breach results
   when any are returned.

This process uses public repository and commit metadata. It does not access
private repositories. It authenticates to GitHub only when `GITHUB_TOKEN` (or
`GH_TOKEN`) is set.

## Requirements

- Go **1.27.4** or later, as specified by `go.mod`.
- Network access to GitHub and XposedOrNot.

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

Additional options:

| Option | Default | Purpose |
| --- | --- | --- |
| `-commits` | `25` | Maximum commits to inspect per repository. |
| `-workers` | `16` | Maximum concurrent network requests per username. |
| `-rate` | `5` | Maximum API requests per second. |
| `-proxy` | environment | Proxy URL; defaults to `HTTPS_PROXY`/`HTTP_PROXY`. |
| `-verbose` | `false` | Print every discovered email address. |

Set `GITHUB_TOKEN` (or `GH_TOKEN`) to authenticate to GitHub and raise the API
rate limit. No proxy list is downloaded or used.

## Output and current limitations

- By default the program prints only the number of unique email addresses found
  per account. Pass `-verbose` to print the full address map; treat terminal
  output as potentially sensitive.
- No breach result is printed for an address when the API returns no breaches.
- XposedOrNot errors are logged (and "not found" is reported separately), so a
  missing result no longer silently implies the address was checked.
- GitHub requests are paced by `-rate`, retried with exponential backoff, and
  honour `Retry-After` / `X-RateLimit-Reset`. Non-retryable responses such as
  `404` or `401` are reported instead of being retried.
- Repository listing follows pagination up to 1,000 repositories.
- Commit lookup inspects `-commits` records per repository (default 25) and
  paginates when the limit exceeds 100.
- Concurrent network operations per username are bounded by `-workers`.

## Network and privacy notice

RepoSentinel connects directly to GitHub by default. To use a proxy, pass
`-proxy` or set `HTTPS_PROXY`/`HTTP_PROXY`; the tool does not download or use a
public proxy list. Authenticate with `GITHUB_TOKEN` and respect GitHub's rate
limits rather than trying to bypass them.

Email addresses found in commit metadata are sent to XposedOrNot for lookup.
Only assess addresses for which you have an appropriate basis to do so, and
consider the privacy implications before running the tool.

## Project layout

| Path | Purpose |
| --- | --- |
| `main.go` | Parses flags/usernames, configures the client, and runs bounded workers. |
| `internal/repos.go` | Lists public repositories (paginated) and excludes forks. |
| `internal/emails.go` | Reads commit author emails for a repository (paginated, limited). |
| `internal/proxy.go` | Shared GitHub transport, auth/proxy config, retries, and backoff. |
| `internal/httpx/httpx.go` | Request pacing, backoff, and Retry-After helpers. |
| `internal/executer.go` | Coordinates repository processing, deduplication, and breach checks. |
| `internal/data/helpers.go` | Merges email maps. |
| `internal/checker/email_checker.go` | Calls XposedOrNot, parses breaches, and formats results. |


## License

This project is distributed under the MIT License. See [LICENSE](./LICENSE).
