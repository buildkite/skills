---
name: buildkite-agent-runtime
description: >
  This skill should be used when the user asks to "add an annotation",
  "upload artifacts from a step", "share data between steps", "upload pipeline
  dynamically", "request an OIDC token inside a step", "acquire a machine-local lock",
  "get or update a step attribute", "redact a secret from logs", "retrieve a cluster
  secret at runtime", or "debug environment variables in hooks".
  Also use when the user mentions buildkite-agent annotate, buildkite-agent artifact
  upload/download, buildkite-agent meta-data set/get, buildkite-agent pipeline upload,
  buildkite-agent oidc request-token, buildkite-agent step, buildkite-agent lock,
  buildkite-agent env, buildkite-agent secret get, buildkite-agent redactor add,
  buildkite-agent tool sign/keygen, buildkite:webhook, raw webhook payloads, or
  any buildkite-agent subcommand used inside a running job step.
---

# Buildkite Agent Runtime

Use `buildkite-agent` inside running jobs to annotate builds, exchange artifacts and meta-data, upload steps and request credentials. Use the job's existing authentication and keep secrets out of arguments, build state and logs.

## Quick Start

Run tests before deploying. Let the dependency gate deployment and use meta-data only for non-sensitive results.

```yaml
steps:
  - label: ":test_tube: Tests"
    key: test-step
    command: |
      set -euo pipefail
      if ! make test; then
        buildkite-agent meta-data set "tests-passed" "false"
        buildkite-agent annotate "Tests failed" --style error --context test-results
        exit 1
      fi
      buildkite-agent annotate "All tests passed :white_check_mark:" --style "success" --context "test-results"
      buildkite-agent artifact upload "coverage/**/*"
      buildkite-agent meta-data set "tests-passed" "true"
  - label: ":rocket: Deploy"
    depends_on: "test-step"
    if: build.branch == "main" && build.pull_request.id == null
    command: scripts/deploy.sh
```

## Annotations

Surface build results directly on the build page. Annotations support Markdown and HTML.

### Creating annotations

```bash
# Simple text annotation
buildkite-agent annotate "Deploy completed successfully" --style "success" --context "deploy"

# Pipe from a file
buildkite-agent annotate --style "error" --context "test-failures" < test-output.md
```

### Key flags

| Flag | Default | Description |
|------|---------|-------------|
| `--style` | unset | `info`, `warning`, `error`, or `success` |
| `--context` | shared default context | Reuse a context to replace its annotation |
| `--append` | `false` | Append to the existing annotation in the same context |
| `--priority` | `3` | Display priority (1-10). Higher numbers appear first |
| `--scope` | `build` | Use `job` to display on the job instead |

### Replacing vs appending

- **Same `--context` without `--append`** replaces the annotation; **with `--append`** appends below existing content.
- Always use a stable `--context` value so reruns update the same annotation instead of creating duplicates.

> For pipeline-level `notify:` configuration, see the **buildkite-pipelines** skill.

## Artifacts

Upload files as build artifacts, download them in later steps or other builds, and search by glob.

### Upload

```bash
# Upload a single file
buildkite-agent artifact upload "pkg/release.tar.gz"

# Upload with glob pattern
buildkite-agent artifact upload "dist/**/*"
```

### Download

```bash
# Download to current directory
buildkite-agent artifact download "pkg/release.tar.gz" .

# Download from a specific step
buildkite-agent artifact download "dist/*" . --step "build-step"
```

### Search

```bash
# List matching artifacts
buildkite-agent artifact search "pkg/*.tar.gz" --build "$BUILDKITE_BUILD_ID"
```

For symlink handling and retry filters, see `references/flag-reference.md`.

> For the declarative `artifact_paths:` YAML key, see the **buildkite-pipelines** skill. For `bk artifact` CLI commands, see the **buildkite-cli** skill.

## Meta-data

A build-wide key-value store for sharing state between jobs. Set a value in one job, read it in any other job in the same build.

### Set

```bash
buildkite-agent meta-data set "release-version" "1.4.2"
```

### Get

```bash
VERSION=$(buildkite-agent meta-data get "release-version")
```

Use `--default` to return a fallback value instead of a non-zero exit when the key is missing: `buildkite-agent meta-data get "deploy-env" --default "staging"`.

### Check existence

```bash
# Returns exit code 0 if exists, 100 if not
if buildkite-agent meta-data exists "release-version"; then
  echo "Version already set"
fi
```

### Common patterns

**Block step field values** are stored automatically as meta-data. Retrieve them by field key:

```bash
# After a block step with fields: [{key: "release-name", text: "Release Name"}]
RELEASE_NAME=$(buildkite-agent meta-data get "release-name")
```

**Raw webhook payloads** are available in webhook-triggered builds, while the webhook data remains cached. Read the special `buildkite:webhook` key when automation needs fields that are not promoted to first-class environment variables, such as the original pull request comment body.

```bash
set +x
set -eo pipefail
COMMENT_BODY=$(buildkite-agent meta-data get buildkite:webhook | jq -er '.comment.body | strings')
```

## Pipeline Upload

Treat webhook fields, branch names and block input as untrusted data. Validate expected values and serialize generated pipelines with a JSON or YAML encoder. Never splice input into command text.

In uploaded YAML, use `$$VAR` to defer expansion to the job shell, or `--no-interpolation` to disable agent expansion for the whole file. In standalone scripts use ordinary `$VAR`. Quote heredoc delimiters to prevent shell expansion before upload.

### Basic usage

```bash
# Upload a specific file
buildkite-agent pipeline upload .buildkite/deploy-steps.yml

# Upload only after generation succeeds
pipeline=$(./scripts/generate-pipeline.sh) || exit 1
[[ -n $pipeline ]] || exit 1
buildkite-agent pipeline upload --no-interpolation <<< "$pipeline"
```

### Replace mode

Each upload inserts steps immediately after the uploading step. Successive uploads from one job appear in reverse order. Use `depends_on` for execution order. Use `--replace` only when one uploader owns all pending steps. Running jobs continue.

```bash
# Replace all remaining steps with the uploaded ones
buildkite-agent pipeline upload --replace .buildkite/new-pipeline.yml
```

### Key flags

| Flag | Default | Description |
|------|---------|-------------|
| `--replace` | `false` | Replace remaining pipeline steps instead of appending |
| `--no-interpolation` | `false` | Skip environment variable interpolation in the uploaded YAML |
| `--dry-run` | `false` | Print the parsed pipeline without uploading; avoid logging interpolated secrets |

> For pipeline YAML syntax and step types, see the **buildkite-pipelines** skill.

## OIDC Tokens

Request short-lived OpenID Connect tokens from within a job step for authenticating to external services (cloud providers, package registries) without static credentials.

### Basic token request

```bash
# AWS — request token with STS audience
set +x
TOKEN=$(buildkite-agent oidc request-token --audience "sts.amazonaws.com") || exit 1
```

### Key flags

| Flag | Default | Description |
|------|---------|-------------|
| `--audience` | API default | Must match the OIDC provider audience configuration |
| `--lifetime` | `0` (API default) | Token lifetime in seconds. When 0 or omitted, the API chooses a default lifetime |
| `--claim` | — | Optional claims to include (e.g., `organization_id,pipeline_id`). Repeatable |
| `--aws-session-tag` | — | Claims to map as AWS session tags. Repeatable |

See the [OIDC command reference](https://buildkite.com/docs/agent/cli/reference/oidc) for provider examples.

## Step Management

Read or modify step attributes at runtime. Useful for conditional logic within steps and build automation.

### Get step attributes

```bash
# Use the current step ID, even when the step has no key
LABEL=$(buildkite-agent step get label)

# Get another step's state
STATE=$(buildkite-agent step get "state" --step "deploy-step")

# Get the entire step as JSON
STEP_JSON=$(buildkite-agent step get --step "test-step" --format json)
```

### Update step attributes

```bash
# Update a step's label dynamically
buildkite-agent step update "label" ":rocket: Deploying v${VERSION}"

# Append to an existing label
buildkite-agent step update "label" " (retried)" --step "build-step" --append
```

### Cancel a step

```bash
# Cancel all unfinished jobs for a step
buildkite-agent step cancel --step "optional-step"

# Force-cancel a running step
buildkite-agent step cancel --step "stuck-step" --force
```

### Key flags

| Flag | Default | Description |
|------|---------|-------------|
| `--step` | `$BUILDKITE_STEP_ID` | Step key or UUID to target |
| `--build` | current build | Build UUID (for cross-build operations) |
| `--format` | — | Output format for `get` (use `json` for complex attributes) |
| `--append` | `false` | Append to existing value instead of replacing (`step update` only) |
| `--force` | `false` | Cancel after the grace period even if artifact uploads are unfinished (`step cancel` only) |

## Machine-local Locks

Use locks only for processes sharing the same machine and Agent API socket directory. Enable the `agent-api` experiment on the agent. Locks are not scoped to a build and do not synchronize separate hosts.

> For cross-machine concurrency groups, see the **buildkite-pipelines** skill.

### Acquire / release pattern

```bash
#!/bin/bash
set -euo pipefail

# Acquire lock — blocks until available, returns a token
token=$(buildkite-agent lock acquire "database-migration" --lock-wait-timeout 5m)
trap 'buildkite-agent lock release "database-migration" "${token}"' EXIT

# Critical section — only one job runs this at a time
bundle exec rails db:migrate
```

### Do / done pattern (one-time setup)

Include the build ID for per-build setup. Only call `lock done` after success. Other callers wait for completion or fail on timeout; do not treat a failed `lock do` as `done`.

```bash
#!/bin/bash
set -euo pipefail
key="test-env-setup-${BUILDKITE_BUILD_ID}"
state=$(buildkite-agent lock do "$key" --lock-wait-timeout 5m)
case $state in
  do)
    ./scripts/prepare-shared-assets.sh
    buildkite-agent lock done "$key" ;;
  done) ;;
  *) exit 1 ;;
esac
./scripts/run-tests.sh
```

### Key flags

| Flag | Default | Description |
|------|---------|-------------|
| `--lock-wait-timeout` | `0` (unbounded) | Limit the wait for `acquire` or `do`, not the lifetime of a lock |
| `--lock-scope` | `machine` | Only supported scope |

## Environment

Inspect and modify the job's environment variables. Primarily useful for debugging lifecycle hooks and understanding what environment changes hooks made.

```bash
# Get a specific non-sensitive variable
buildkite-agent env get BUILDKITE_BUILD_NUMBER

# Set variables for subsequent hooks and the command (KEY=value format)
buildkite-agent env set DEPLOY_TARGET=production "APP_NAME=My App"
```

Avoid `env dump` and unqualified `env get`: both expose the entire job environment. In a hook, check variable presence without printing values. See `references/patterns-and-recipes.md` for an example.

> For agent lifecycle hooks and `buildkite-agent.cfg` configuration, see the [agent hooks](https://buildkite.com/docs/agent/hooks) and [agent configuration](https://buildkite.com/docs/agent/self-hosted/configure) documentation.

## Secrets

Retrieve cluster secrets at runtime from within job steps. Secrets retrieved this way are automatically added to the log redactor.

### Basic usage

```bash
set +x
set -euo pipefail
token=$(buildkite-agent secret get API_TOKEN)
API_TOKEN="${token:?}" ./scripts/deploy.sh
unset token
```

### Key flags

| Flag | Default | Description |
|------|---------|-------------|
| `--format` | `default` | Output format: `default` (single secret prints value, multiple prints JSON), `json`, or `env` (KEY="value" pairs) |
| `--skip-redaction` | `false` | Do not add the secret value to the log redactor |
| `--job` | current job | Job ID context |

Use `--format json` with a JSON parser for multiple keys. Never evaluate secret output as shell code. Keep retrieval separate from `export` or a consuming command so a failed lookup stops the script.

> For setting up cluster secrets, see the [Buildkite Secrets documentation](https://buildkite.com/docs/pipelines/security/secrets/buildkite-secrets). For the declarative `secrets:` pipeline YAML key, see the **buildkite-pipelines** skill.

## Log Redaction

Register externally retrieved secrets before use. Redaction only affects subsequent job logs, not artifacts, annotations or meta-data. Never print a secret to test redaction.

### Basic usage

```bash
set +x
set -euo pipefail
token=$(vault kv get -field=token secret/myapp/api)
printf '%s' "${token:?}" | buildkite-agent redactor add
API_TOKEN="$token" ./scripts/deploy.sh
unset token
```

### When to use redactor vs secret get

| Scenario | Use |
|----------|-----|
| Secret stored in Buildkite cluster secrets | `buildkite-agent secret get` (auto-redacts) |
| Secret from external vault (HashiCorp Vault, AWS SSM, etc.) | Fetch externally, then `buildkite-agent redactor add` |
| Computed sensitive value (temporary token, derived key) | `buildkite-agent redactor add` |

## Tool Signing

Sign pipeline YAML so that agents can verify step integrity before execution. The `tool sign` command takes a pipeline file (not individual steps) and annotates it with signatures.

### Sign a pipeline from a file

```bash
# Sign a pipeline YAML file using a local JWKS key
buildkite-agent tool sign pipeline.yml \
  --jwks-file /path/to/private-key.json \
  --repo "git@github.com:org/repo.git"
```

### Sign via the GraphQL API

```bash
# Supply BUILDKITE_GRAPHQL_TOKEN through the trusted signing environment
set +x
: "${BUILDKITE_GRAPHQL_TOKEN:?}"
buildkite-agent tool sign \
  --organization-slug my-org \
  --pipeline-slug my-pipeline \
  --jwks-file /path/to/private-key.json \
  --update
```

### Generate a signing key pair

```bash
# Run in a private directory outside the checkout
umask 077
buildkite-agent tool keygen --alg ES512
```

Configure verification on the agent; there is no `tool verify` command. See [signed pipelines](https://buildkite.com/docs/agent/self-hosted/security/signed-pipelines) for rollout guidance.

## Common Mistakes

| Mistake | What happens | Fix |
|---------|-------------|-----|
| Missing `--context` on `annotate` | Unrelated updates can overwrite the default annotation | Use a stable context per result |
| Forgetting to quote artifact glob patterns | Shell expands globs before `buildkite-agent` sees them | Always quote: `"dist/**/*"` not `dist/**/*` |
| Reading `meta-data get` before the writing job completes | Key may be missing or stale | Use `depends_on` or `wait` to enforce ordering |
| Using `pipeline upload --replace` unintentionally | Removes all remaining steps in the build | Only use `--replace` when intentionally rebuilding the entire pipeline |
| Not releasing locks on script failure | Other jobs can block indefinitely | Use an EXIT trap for `acquire` and bound the wait; SIGKILL bypasses traps |
| Using `--skip-redaction` with secrets | Logs can expose secret values | Leave redaction enabled and never print secrets |
| Calling `env set` expecting it to affect the current shell | Variable is set for subsequent hooks/phases, not the current script | Use `export VAR=value` for current-script variables; `env set` for cross-phase |
| Uploading commands with unescaped `$VAR` | The uploader expands job variables too early | Use `$$VAR` or `--no-interpolation` |

## Additional Resources

### Reference Files
- **`references/flag-reference.md`** — Command flags, defaults and version differences
- **`references/patterns-and-recipes.md`** — Advanced multi-subcommand patterns: test failure annotation pipelines, cross-job state machines, OIDC-authenticated Docker push, parallel job coordination with locks, environment debugging

## Further Reading

- [Agent CLI — annotate](https://buildkite.com/docs/agent/cli/reference/annotate.md)
- [Agent CLI — artifact](https://buildkite.com/docs/agent/cli/reference/artifact.md)
- [Agent CLI — meta-data](https://buildkite.com/docs/agent/cli/reference/meta-data.md)
- [Agent CLI — pipeline](https://buildkite.com/docs/agent/cli/reference/pipeline.md)
- [Agent CLI — lock](https://buildkite.com/docs/agent/cli/reference/lock.md)
