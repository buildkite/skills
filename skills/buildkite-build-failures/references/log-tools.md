# Log Tools Reference

Detail for `tail_logs`, `search_logs`, and `read_logs` in the Buildkite MCP server. Read this after `get_build_failure_summary` when one job needs deeper log inspection.

## Contents

- [Search Patterns by Failure Type](#search-patterns-by-failure-type)
- [Context Settings](#context-settings)
- [Inverted and Reverse Search](#inverted-and-reverse-search)
- [Running Builds and Cache](#running-builds-and-cache)
- [Token Cost per Call](#token-cost-per-call)
- [Summary Size Controls](#summary-size-controls)

## Search Patterns by Failure Type

Patterns are Go RE2 regular expressions and are case-insensitive unless `case_sensitive` is `true`. RE2 has no lookahead, lookbehind, or backreferences.

- General errors: `error|failed|exception`
- Crashes: `fatal|panic|abort|segmentation fault`
- Build and compile: `build failed|compilation error|linking error|cannot find`
- Tests: `test.*failed|assertion.*failed|expected.*but got`
- Network and infrastructure: `timeout|timed out|connection refused|dns|network.*error`
- Permissions: `permission denied|access denied|unauthorized|forbidden`
- Out of memory: `out of memory|oomkilled|exit code 137|signal: killed`

Example `search_logs` call:

```json
{
  "org_slug": "my-org",
  "pipeline_slug": "my-app",
  "build_number": "429",
  "job_id": "0190046e-e199-453b-a302-a21a4d649d31",
  "pattern": "TestCheckoutTotals|--- FAIL",
  "context": 3,
  "limit": 20
}
```

Start with a narrow, specific pattern taken from the summary's log tail, such as the failing test name or the error class. A broad pattern such as `error` matches log noise in most builds.

## Context Settings

| Purpose | Setting |
|---------|---------|
| General investigation | `context: 3` to `5` |
| Multi-line errors and stack traces | `after_context: 20`, `before_context: 2` |
| Complex error flows | `context: 10` to `20` |

A non-zero `context` overrides `before_context` and `after_context`. Set `context: 0` to use the asymmetric settings.

## Inverted and Reverse Search

- `invert_match: true` returns entries that do not match the pattern. Use it only with a narrow pattern and a `limit`, for example to remove progress lines from a noisy section.
- `reverse: true` searches backward from the end of the log when `seek_start` is zero or omitted. Set a positive `seek_start` to search backward from a known failure row.

## Running Builds and Cache

The server caches log data:

- Logs of finished jobs are cached permanently.
- Logs of running jobs use a 30-second cache TTL by default.
- Set `cache_ttl` to a Go duration, such as `"10s"`, to change the TTL for a running job.
- Set `force_refresh: true` only when the latest output of a running job is necessary.

For a running build, call `wait_for_build`. It polls for up to 45 seconds. When it returns `finished: false`, call it again. After about ten calls, stop and report `build_elapsed_seconds`. Check the state even when `finished: true`: a build waiting at a block step also ends the wait.

## Token Cost per Call

Approximate cost of each call:

| Call | Tokens |
|------|--------|
| `tail_logs` with `tail: 50` | 800 to 1,200 |
| `search_logs` with `limit: 20` and `context: 3` | 1,000 to 2,000 |
| `read_logs` with `limit: 100` | 1,500 to 2,500 |

Start with low limits and raise them only when the returned lines end before the cause.

## Summary Size Controls

`get_build_failure_summary` accepts these parameters to reduce or extend its output:

| Parameter | Default | Description |
|-----------|---------|-------------|
| `log_tail` | `50` | Log lines per failed, timed-out, canceled, or promised-failing job (maximum 200) |
| `max_jobs` | `10` | Problem jobs to return (maximum 50; the server can enforce a lower maximum) |
| `max_annotations` | `20` | Error and warning annotations (maximum 100) |
| `max_failed_tests` | `50` | Failed Test Engine tests for the build (maximum 100) |
| `max_test_runs` | `5` | Test Engine runs scanned for failure details (maximum 20) |
| `max_artifacts` | `10` | Artifacts listed across the failed jobs (maximum 100) |
| `content_limit_bytes` | `262144` | Response size limit. Lower it for clients with small tool-result limits |
| `include_logs` | `true` | Include log tails |
| `include_annotations` | `true` | Include annotation bodies |
| `include_failed_tests` | `true` | Include failed Test Engine tests |
| `include_failure_expanded` | `true` | Include stack traces in failed tests |
| `include_artifacts` | `true` | List job artifacts |
| `include_never_ran_jobs` | `true` | List `waiting_failed`, `blocked_failed`, `unblocked_failed`, and `broken` jobs in the remaining `max_jobs` slots |

Blocking failures fill `max_jobs` first, then canceled jobs, then soft-failed jobs, then jobs that never ran.
