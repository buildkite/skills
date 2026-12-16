---
name: buildkite-preflight
description: "Runs Buildkite CI builds against changes in the local working tree. Use when asked to run preflight or run CI."
---

# Buildkite Preflight

Preflight runs CI builds against changes in the local working tree. It's intended to provide a feedback loop for evaluating local changes in CI by providing a single command to run the entire commit/push/run loop.

## When to Run Preflight

Run preflight only when authorized to push a working-tree snapshot and start CI. Local testing alone does not authorize a push. Offer preflight after local tests pass or after fixing a CI failure.

## Before Running

- Verify the `origin` push destination and specify the pipeline in `{org}/{pipeline}` form. Preflight bypasses pipeline branch filters and the push can trigger other pipelines. Check for deploys and other side effects.
- Review every commit reachable from `HEAD` that the destination does not already have. Inspect intermediate diffs, including deleted files. The snapshot has `HEAD` as its parent, so the push includes unpublished history even with a clean working tree.
- Review `git status --short --untracked-files=all` and inspect the proposed contents, including untracked files. Stop if secrets or unrelated private changes would be pushed. Deleting the branch does not retract the upload.
- Ensure `bk auth` is pointed at the right Buildkite organization when the pipeline slug relies on local config
- Requires a git repository with at least one commit and push access to `origin`
- Requires `read_builds`, `write_builds`, and `read_pipelines` scopes; and `read_suites` for Test Engine results.

## Running Preflight

```bash
# Human-readable output that works well in agent shells
bk preflight --pipeline my-org/my-pipeline --watch --text

# Start a run and return as soon as the build enters the failing state
bk preflight --pipeline my-org/my-pipeline --watch

# Wait for a terminal build state instead of fast-failing
bk preflight --pipeline my-org/my-pipeline --watch --exit-on=build-terminal

# Start the build and exit immediately
bk preflight --pipeline my-org/my-pipeline --no-watch

# Leave the remote preflight branch and build running on early exit
bk preflight --pipeline my-org/my-pipeline --watch --no-cleanup

# Wait for 30s after build completion for Test Engine summaries
bk preflight --pipeline my-org/my-pipeline --watch --await-test-results 30s
```

Do not set a timeout on a watched preflight run.

## How It Works

Preflight executes the following workflow:

1. **Snapshot** - Captures staged, unstaged, and untracked files using a temporary git index, without modifying the real index or working tree.
2. **Commit** - Creates a distinct preflight commit on top of `HEAD`, even when the tree is clean, so the run has its own commit status context.
3. **Push** - Pushes that commit to `refs/heads/bk/preflight/<uuid>` on `origin`.
4. **Create Build** - Calls the Buildkite Create Build API and sets `PREFLIGHT=true`, `PREFLIGHT_SOURCE_COMMIT`, and `PREFLIGHT_SOURCE_BRANCH` when available.
5. **Monitor** - Watches the build and emits operation events, build status updates, job failures, retry-passed jobs, and a final summary.
6. **Cleanup** - A watched run attempts to delete the remote branch. On fast failure or interruption it also attempts to cancel the build. `--no-cleanup` skips both actions. `--no-watch` leaves the branch and build in place.

The working tree is never disrupted, so you can keep editing while the build runs.

## Reading the Result

- The default exit policy is `build-failing`, so the preflight command exits as soon as the build enters the `failing` state.
- `--exit-on=build-terminal` waits for a terminal build state (passed, failed, canceled).
- `--await-test-results` waits after build completion for Test Engine rollups when test runs exist.
- Final job summaries cover hard-failed script jobs and exclude non-script, broken, and soft-failed jobs
- Use the failed job UUID with `bk job log "$JOB_UUID"`. The deprecated `-b` and `-p` flags are ignored.
- When analytics are available, the final summary shows per-suite passed/failed/skipped counts and up to 10 failed tests.
- Test failures include the test name and location; reproduce the failure locally and fix it.
- If a failure is flaky/unrelated to your changes, note it to the user rather than trying to fix it.

Extract both results from one watched run. Use Bash `pipefail` so a successful `jq` does not mask a failed preflight. `--no-watch` and interrupted runs emit no summary.

```bash
set -o pipefail
bk preflight --pipeline my-org/my-pipeline --watch --json \
  | jq -c 'select(.type == "build_summary") | {build_state, incomplete, build_canceled, failed_jobs: [.failed_jobs[]? | {id, name}], failed_tests: .tests.failures}'
```

## Output Modes

- Use `--text` for plain text logs that are easy to read in tool output
- Use `--json` when you need structured event data
- If neither flag is set, `bk` uses the interactive TTY UI when stdout is a terminal and plain text otherwise

## Running a Preflight Build

### Basic usage

```bash
# Run preflight and watch until completion
bk preflight --pipeline my-org/my-pipeline --watch --exit-on=build-terminal

# Run without watching (starts the build and exits)
bk preflight --pipeline my-org/my-pipeline --no-watch

# Skip confirmation prompts (useful in scripts)
bk preflight --pipeline my-org/my-pipeline --watch --yes

# Keep the remote preflight branch after the build finishes
bk preflight --pipeline my-org/my-pipeline --watch --no-cleanup

# Use plain text output in non-interactive environments
bk preflight --pipeline my-org/my-pipeline --watch --text

# Use JSONL output when another tool needs structured events
bk preflight --pipeline my-org/my-pipeline --watch --json

# Wait for 10s for Test Engine results after build completion
bk preflight --pipeline my-org/my-pipeline --watch --await-test-results 10s
```

Do not set a timeout on the bash tool running preflight.

### Pipeline resolution

The `--pipeline` flag accepts either a pipeline slug or `{org slug}/{pipeline slug}`:

```bash
# With org prefix (explicit)
bk preflight --pipeline my-org/my-pipeline --watch

# Pipeline slug only (org resolved from bk config)
bk preflight --pipeline my-pipeline --watch
```

## Flags

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--pipeline` | `-p` | auto-detected | Pipeline to build (`{slug}` or `{org}/{slug}`) |
| `--[no-]watch` | | `true` | Watch until the exit condition is met |
| `--exit-on` | | `build-failing` | Exit on `build-failing` or `build-terminal` |
| `--interval` | | `2` | Polling interval in seconds when watching |
| `--no-cleanup` | | `false` | Skip deleting the remote preflight branch after the build finishes |
| `--await-test-results` | | off | Wait for Test Engine summaries after build completion (30s when specified without a duration) |
| `--text` | | `false` | Use plain text output instead of the interactive UI |
| `--json` | | `false` | Emit one JSON object per event (JSONL) |
| `--yes` | `-y` | `false` | Skip all confirmation prompts |
| `--no-input` | | `false` | Disable all interactive prompts |
| `--quiet` | `-q` | `false` | Suppress progress output |
| `--no-pager` | | `false` | Disable pager for text output |
| `--debug` | | `false` | Enable debug output for REST API calls |

## Exit Codes

Check the exit code to determine the build result:

| Exit Code | Meaning | Action |
|-----------|---------|--------|
| `0` | Watched build passed, or `--no-watch` started the build | For `--no-watch`, check the build before reporting success |
| `1` | Generic error | Check error message for details |
| `9` | Build finished without passing, including cancellation | Check the final state and failed jobs |
| `10` | Build was failing at early exit | Check `build_canceled` and refresh the state before assuming it is still running |
| `11` | Build incomplete (scheduled/running/blocked) | Build hasn't finished yet |
| `12` | Unknown build state | Investigate the build on Buildkite |
| `130` | User aborted (Ctrl+C) | Re-run when ready |

## Further Reading

- [Buildkite CLI overview](https://buildkite.com/docs/platform/cli)
- [CLI command reference](https://buildkite.com/docs/platform/cli/reference)
- [CLI installation](https://buildkite.com/docs/platform/cli/installation)

## Optional Workflow: Act On A Failure And Check Back Later

Begin fixing the first failure as soon as preflight exits with an incomplete build result because the build is failing. Check the same build's summary while it continues, then query failed jobs directly for subsequent failures. This allows you to quickly iterate on the first failure, and gather further failures in parallel. Use the `bk preflight --no-cleanup` option to ensure that build is not canceled on fast failure.

```bash
bk preflight --pipeline my-org/my-pipeline --watch --no-cleanup --text
```

`bk preflight` will return as soon as the build transitions to `failing`, using the default `--exit-on=build-failing` behavior. Setting the `--no-cleanup` flag is required if you want the build to continue running to completion.

Workflow:

1. Wait for preflight to exit on build failing (the default --exit-on condition).
2. Inspect the failed build's jobs logs and test failures and start fixing the issue immediately.
3. Keep both the build number and preflight UUID from the run output.
4. Check the build state without downloading jobs, artifacts, annotations, or expanded pipeline details. Query failed jobs separately through the REST List Jobs endpoint:

```bash
bk build view 429 -p my-org/my-pipeline --summary --text
bk job list --pipeline my-org/my-pipeline --build 429 --state failed --no-limit --text
```

5. After the build reaches a terminal state and you no longer need the remote preflight branch, clean it up explicitly:

```bash
bk preflight cleanup --pipeline my-org/my-pipeline --preflight-uuid "${PREFLIGHT_UUID:?Set PREFLIGHT_UUID}" --dry-run --text
```

Check the preview and confirm no build still needs the branch, including blocked builds in other pipelines. Repeat without `--dry-run` to delete only that branch. Cleanup can also remove branches with no visible build.
