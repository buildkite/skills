# Buildkite Agent Runtime — Flag Reference

Selected flags for agent v3.138 and v4.22. Check `buildkite-agent <command> --help` on the job's agent for version-specific options. Defaults below assume no configuration overrides.

## Shared flags

Let the job supply credentials. Commands that talk to the Buildkite API use the agent **access** token, not an agent registration token. Do not pass tokens in command arguments. `env` uses the local Job API and `lock` uses the local Agent API instead.

| Flag | Default | Description |
|------|---------|-------------|
| `--agent-access-token` | `$BUILDKITE_AGENT_ACCESS_TOKEN` | Authenticate API requests |
| `--endpoint` | agent endpoint | Override the agent API endpoint |
| `--no-color` | `false` | Disable colored output |
| `--debug` | `false` | Enable debug logging; avoid around secrets |

## annotate

Pass the body as an argument or via stdin. Omit the body to update only the style of an existing annotation.

| Flag | Default | Description |
|------|---------|-------------|
| `--style` | unset | `info`, `warning`, `error`, or `success` |
| `--context` | shared default context | Identifier up to 100 characters; reuse to replace |
| `--append` | `false` | Append content to the same context |
| `--priority` | `3` | Display priority from 1 to 10, highest first |
| `--job` | current job | Originating job UUID |
| `--scope` | `build` | Display on the build or `job` |

## artifact upload

Quote patterns, including lists: `buildkite-agent artifact upload 'logs/*.log;dist/**/*'`. For a literal filename containing `;`, use both `--literal` and `--delimiter ''`.

| Flag | Default | Description |
|------|---------|-------------|
| `--job` | current job | Associate uploads with this job UUID |
| `--content-type` | auto-detected | Set the MIME type |
| `--literal` | `false` | Disable glob expansion |
| `--delimiter` | `;` | Split the argument into multiple paths |
| `--glob-resolve-follow-symlinks` | `false` | Follow directory symlinks when resolving globs |
| `--upload-skip-symlinks` | `false` | Skip file symlinks after glob resolution |

## artifact download, search and shasum

Use `artifact download QUERY DESTINATION` to fetch files, `artifact search QUERY` to list matches, and `artifact shasum QUERY` to print the hash of a single match.

| Flag | Default | Description |
|------|---------|-------------|
| `--step` | all steps | Narrow the query by step key, label or job ID |
| `--build` | current build | Select a build UUID |
| `--include-retried-jobs` | `false` | Include artifacts from earlier attempts |
| `--format` | `%j %p %c\n` | Search only: use `%p\n` for one path per line |
| `--allow-empty-results` | `false` | Search only: succeed on no matches |
| `--sha256` | `false` | Shasum only: request SHA-256 instead of SHA-1; fail if unavailable |

## meta-data set, get, exists and keys

Pass a nonblank value to `set` as the second argument or via stdin. `exists` returns 0 for a present key and 100 for an absent key. Treat other nonzero statuses as errors. `keys` prints one key per line.

| Flag | Default | Description |
|------|---------|-------------|
| `--job` | current job | Use the job's build |
| `--build` | current build | Override the job's build by UUID for reads only; `set` has no `--build` |
| `--default` | none | `get` only: return a fallback on a missing key, not on general API errors |

## pipeline upload

Specify files explicitly or supply YAML or JSON on stdin. Without either, the agent searches conventional paths such as `.buildkite/pipeline.yml`. Check generated data before uploading; secret detection cannot identify every credential.

| Flag | Default | Description |
|------|---------|-------------|
| `--replace` | `false` | Replace remaining steps rather than insert after the upload step |
| `--no-interpolation` | `false` | Skip agent variable expansion; does not prevent shell expansion |
| `--dry-run` | `false` | Print the parsed pipeline without uploading; output can expose interpolated values |
| `--format` | `json` | Dry run output: `json` or `yaml` |
| `--reject-secrets` | `false` | v3: reject detected secrets instead of warning |
| `--allow-secrets` | `false` | v4: opt out of rejection; leave disabled |
| `--job` | current job | Upload from this job UUID |

## oidc request-token

Capture stdout with shell tracing disabled or pipe directly to a tool that accepts tokens on stdin.

| Flag | Default | Description |
|------|---------|-------------|
| `--audience` | API default | Set the token's `aud` claim |
| `--lifetime` | `0` | Seconds; zero requests the API's default lifetime |
| `--claim` | none | Repeat for additional claims |
| `--aws-session-tag` | none | Repeat for claims to map to AWS session tags |
| `--format` | `jwt` | Token output format: `jwt` or `gcp` |
| `--job` | current job | Job UUID to claim |
| `--skip-redaction` | `false` | Disable token redaction; leave disabled |

## step get, update and cancel

Use `step get --format json` without an attribute for the whole step. Pass an attribute and value to `step update` or pipe the value on stdin. Changing a running step's label can leave an old commit status under the original label.

| Flag | Default | Description |
|------|---------|-------------|
| `--step` | `$BUILDKITE_STEP_ID` | Step key or step UUID |
| `--build` | current build | Build UUID for step key lookup |
| `--format` | unset | `get`: use `json` for complex attributes |
| `--append` | `false` | `update`: append instead of replacing |
| `--force` | `false` | `cancel`: mark unfinished jobs canceled after the grace period, even if artifact uploads are incomplete |
| `--force-grace-period-seconds` | v3: `10`, v4: `15` | `cancel --force`: seconds to wait for uploads |

## lock acquire, release, do, done and get

Use only on one machine with the `agent-api` experiment enabled and the same agent socket directory. These commands do not coordinate separate hosts.

- `lock acquire KEY` waits for exclusive access and prints a token. Pass it to `lock release KEY TOKEN` on exit.
- `lock do KEY` prints `do` for the worker or waits for `lock done KEY` and prints `done`. Only the worker should mark successful completion. A timeout is an error, not completion.
- `lock get KEY` prints the current value or an empty string for an unused key. Use only for inspection: the value can change immediately.

| Flag | Default | Description |
|------|---------|-------------|
| `--lock-scope` | `machine` | Only supported scope |
| `--sockets-path` | agent socket directory | Directory containing the Agent API sockets |
| `--lock-wait-timeout` | `0` (unbounded) | `acquire` and `do`: bound the wait, e.g. `5m`. Does not expire a held lock |

## env dump, get, set and unset

`dump` and `get` without names expose the entire job environment. Never log or persist it. Request specific non-sensitive names instead. Changes affect subsequent phases, not the calling shell.

| Command | Flag | Default | Description |
|---------|------|---------|-------------|
| `env dump` | `--format` | `json` | JSON output; `json-pretty` for indented JSON |
| `env get` | `--format` | `plain` | One key prints its value; multiple keys print `KEY=value`. Also accepts `json` and `json-pretty` |
| `env set`, `env unset` | `--input-format` | `plain` | Supply `KEY=value` pairs to set or names to unset; use `json` for JSON input |
| `env set`, `env unset` | `--output-format` | `plain` | Use `quiet` to suppress output, or `json` or `json-pretty` for structured output |

## secret get and redactor add

Treat secret output as data, never shell code. Use `--format json` for multiple secrets and parse with a JSON parser. Register external values before use; redaction does not protect artifacts, annotations or transformed values.

| Command | Flag | Default | Description |
|---------|------|---------|-------------|
| `secret get` | `--format` | `default` | One key prints its value; multiple keys return JSON. Also accepts `json` and `env` |
| `secret get` | `--skip-redaction` | `false` | Disable registration with the Job API redactor; leave disabled |
| `secret get` | `--job` | current job | Job UUID |
| `redactor add` | `--format` | `none` | Read a single value from stdin or a file, trimming outer whitespace. Use `json` for values in a JSON object |
| `redactor add` | `--apply-vars-filter` | `false` | Filter JSON values by variable name and minimum length; excluded values remain unmasked |

## tool sign

Sign a pipeline from a file or stdin, or retrieve it through GraphQL. Keep signing keys outside the checkout. Verification runs in the configured agent, not a `tool verify` subcommand.

| Flag | Default | Description |
|------|---------|-------------|
| `--jwks-file` | `$BUILDKITE_AGENT_JWKS_FILE` | Private signing key set |
| `--jwks-key-id` | `$BUILDKITE_AGENT_JWKS_KEY_ID` | Select a key from the set |
| `--repo` | `$BUILDKITE_REPO` | Repository URL for local signing |
| `--signing-aws-kms-key` | `$BUILDKITE_AGENT_AWS_KMS_KEY` | AWS KMS key instead of JWKS |
| `--signing-gcp-kms-key` | `$BUILDKITE_AGENT_GCP_KMS_KEY` | GCP KMS key instead of JWKS |
| `--graphql-token` | `$BUILDKITE_GRAPHQL_TOKEN` | Use the environment variable for GraphQL signing |
| `--organization-slug` | `$BUILDKITE_ORGANIZATION_SLUG` | Organization for GraphQL lookup |
| `--pipeline-slug` | `$BUILDKITE_PIPELINE_SLUG` | Pipeline for GraphQL lookup |
| `--update` | `false` | Update the pipeline in Buildkite after signing |
| `--no-confirm` | `false` | Skip confirmation for `--update` |
| `--debug-signing` | `false` | Log signing details; can expose secrets |

## tool keygen

| Flag | Default | Description |
|------|---------|-------------|
| `--alg` | v3: `EdDSA`, v4: `ES512` | JWS signing algorithm |
| `--key-id` | random | Key ID for the generated pair |
| `--private-jwks-file` | `./<alg>-<key-id>-private.json` | Private key output path |
| `--public-jwks-file` | `./<alg>-<key-id>-public.json` | Public key output path |
