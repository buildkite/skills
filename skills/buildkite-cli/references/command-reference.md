# CLI Command Reference

Detailed flags, examples, and usage for less-common `bk` CLI commands and full filter tables. For core commands (builds, jobs, pipelines, secrets, artifacts), see `SKILL.md`. Run `bk <command> --help` for the authoritative, version-specific flag list.

## Installation

### Homebrew (macOS and Linux)

```bash
brew install buildkite/buildkite/bk
```

### Binary download

Download pre-built binaries from the [GitHub releases page](https://github.com/buildkite/cli/releases). Extract and place the `bk` binary on the system PATH.

### Update and version

```bash
bk update      # updates in place, or prints the brew/mise command if managed
bk version     # print the installed version
bk --version   # same, top-level flag
```

## Authentication and Configuration

### `bk auth`

| Subcommand | Description |
|------------|-------------|
| `login` | OAuth login (or `--token` for token login); stores credentials in the keychain |
| `status` | Show the current session (`-o json` for structured output) |
| `token` | Print the stored API token to stdout |
| `switch` (alias `use`) | Switch the active organization |
| `logout` | Clear stored credentials (`--all` removes every org) |

`bk auth login` flags:

| Flag | Default | Description |
|------|---------|-------------|
| `--scopes` | all available | OAuth scopes; supports the `read_only` group, e.g. `--scopes "read_only write_builds"` |
| `--org` | — | Organization slug or UUID to request access for |
| `--token` | — | API token for non-OAuth login (requires `--org`) |
| `--device` | `false` | Device authorization flow for headless machines |
| `--credential-store` | `auto` | Token store: `auto`, `keyring`, or `shm` (in-memory `/dev/shm`) |

### `bk configure`

When OAuth is unavailable, enter tokens at the masked prompt. In CI, inject `BUILDKITE_API_TOKEN` directly instead of passing it as a command argument.

```bash
bk configure --org my-org
bk configure add --org second-org
```

### `bk config`

Persistent CLI settings. User config is global; `--local` writes `.bk.yaml` in the current directory.

```bash
bk config list                       # effective config (add --local or --global)
bk config get output_format
bk config set output_format json
bk config unset output_format
```

Valid keys: `selected_org`, `output_format` (`json`/`yaml`/`text`), `no_pager`, `quiet`, `no_input`, `pager`, `telemetry`, `credential_store` (`auto`/`keyring`/`shm`).

### Organizations

```bash
bk use my-other-org     # top-level alias for bk auth switch
bk organization list    # alias bk org list; JSON by default
```

## Builds — full filter tables

### `bk build list`

| Flag | Short | Default | Description | Side |
|------|-------|---------|-------------|------|
| `--pipeline` | `-p` | — (org-wide when omitted) | Pipeline slug or `{org}/{slug}` | server |
| `--state` | — | — | Filter by state (comma-separated) | server |
| `--branch` | — | — | Filter by branch (comma-separated) | server |
| `--since` | — | — | Created since (e.g. `1h`, `30m`) | server |
| `--until` | — | — | Created before (e.g. `1h`, `30m`) | server |
| `--creator` | — | — | Filter by creator email or user ID | server |
| `--commit` | — | — | Filter by commit SHA | server |
| `--meta-data` | — | — | Filter by `key=value` (repeatable) | server |
| `--duration` | — | — | Filter by duration with `>`, `<`, `>=`, `<=` (e.g. `">20m"`) | client |
| `--message` | — | — | Filter by message content | client |
| `--limit` | — | `50` | Maximum builds to return | — |
| `--no-limit` | — | `false` | Fetch all builds (overrides `--limit`) | — |
| `--summary` | — | `false` | Return metadata only; exclude jobs and expanded pipeline information | server/output |
| `--output` | `-o` | `json` unless configured | Output format: `text`, `json`, `yaml` (or `--json`/`--yaml`/`--text`) | — |

Valid states: `running`, `scheduled`, `passed`, `failed`, `blocked`, `canceled`, `canceling`, `skipped`, `not_run`.

### `bk build view` / `rebuild` / `download`

These default to the most recent build on the current branch. Shared flags: `-p/--pipeline`, `-b/--branch`, `-u/--user`, `--mine`, `-w/--web` (view and rebuild). `bk build view` adds `-s/--job-states` (comma-separated: `running`, `scheduled`, `passed`, `failed`, `canceled`, `skipped`, `not_run`, `broken`), `--summary`, and output flags. Summary mode excludes jobs and expanded pipeline information and skips artifact and annotation requests; use it for status polling and metadata reads.

### `bk build watch`

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--pipeline` | `-p` | auto-detected | Pipeline slug or `{org}/{slug}` |
| `--branch` | `-b` | current branch | Branch to watch builds for |
| `--interval` | — | `10` | Polling interval in seconds |

## Jobs — full filter tables

### `bk job list`

Pass `--build` when the build number is known. This uses the dedicated cursor-paginated List Jobs endpoint instead of searching build responses. The pipeline can be passed with `--pipeline` or resolved from the current repository or configuration. `--step-key` and `--group-key` require `--build`, can be combined, and remain applied across cursor pages. A step key includes parallel jobs for that step; a group key includes every job in that group. `--limit` remains the total output cap; `--no-limit` follows every cursor page. `--since` and `--until` cannot be combined with `--build`.

| Flag | Default | Description | Side |
|------|---------|-------------|------|
| `--pipeline` (`-p`) | — | Filter by pipeline slug | server |
| `--build` | — | Filter by build number; requires a resolvable pipeline | server |
| `--step-key` | — | Filter by step key; requires `--build` | server with `--build` |
| `--group-key` | — | Filter by group key; requires `--build` | server with `--build` |
| `--since` | — | Builds created since (e.g. `1h`) | server |
| `--until` | — | Builds created before (e.g. `1h`) | server |
| `--queue` | — | Filter by queue key | client with `--build`; server otherwise |
| `--state` | — | Filter by job state (comma-separated) | server with `--build`; GraphQL plus client filtering with `--queue`; client otherwise |
| `--duration` | — | Filter by duration (`>10m`, `<5m`, …) | client |
| `--order-by` | — | Order by `start_time` or `duration` | — |
| `--limit` | `100` | Maximum total jobs to return | — |
| `--no-limit` | `false` | Fetch every jobs page with `--build`; without `--build` or `--queue`, scan beyond the default 200 builds | — |

Other job commands: `bk job retry <uuid>`, `bk job cancel <uuid> [-w]`, `bk job unblock <uuid> [--data '<json>']`, `bk job reprioritize <uuid> <priority>`. The `-p`/`-b` flags on `bk job log` and `bk job reprioritize` are deprecated and ignored — job UUIDs no longer need build context.

## Clusters

```bash
bk cluster list                                  # add -o json for structured output
bk cluster view "$CLUSTER_UUID"
bk cluster create --name "Production" --description "..." --emoji :rocket: --color "#00D974"
bk cluster update "$CLUSTER_UUID" --name "Renamed"
bk cluster delete "$CLUSTER_UUID"
```

### Queues

```bash
bk queue list "$CLUSTER_UUID"                     # --limit / --per-page for paging
bk queue view "$CLUSTER_UUID" "$QUEUE_UUID"
bk queue create "$CLUSTER_UUID" --key deploy --description "Deploy queue" \
  --retry-agent-affinity prefer-different        # or prefer-warmest
bk queue update "$CLUSTER_UUID" "$QUEUE_UUID" --description "Release queue"
bk queue delete "$CLUSTER_UUID" "$QUEUE_UUID"
bk queue pause "$CLUSTER_UUID" "$QUEUE_UUID"       # stop dispatching jobs
bk queue resume "$CLUSTER_UUID" "$QUEUE_UUID"
```

### Maintainers

```bash
bk maintainer list "$CLUSTER_UUID"
bk maintainer create "$CLUSTER_UUID" --user "$USER_UUID"
bk maintainer delete "$CLUSTER_UUID" "$MAINTAINER_ID"
```

## Local Agent

```bash
# Only accept trusted jobs on a dedicated self-hosted queue
bk agent run --version 3.112.0 --queue local-test
bk agent run --cluster-uuid "$CLUSTER_UUID" --queue local-test

# Install the agent binary + a starter config
bk agent install --dest ~/.local/bin --queue local-test
bk agent install --no-token           # skip token/config creation

# Manage registered agents in the org
bk agent list
bk agent view "$AGENT_ID"
bk agent pause "$AGENT_ID"
bk agent resume "$AGENT_ID"
bk agent stop "${AGENT_ID:?Set AGENT_ID}"
```

## Packages

```bash
# Push from a file
bk package push my-files --file-path my-package.tar.gz

# Push via stdin (note the trailing hyphen)
bk package push my-files --stdin-file-name my-package.tar.gz - < my-package.tar.gz

# Open in the browser after pushing
bk package push my-files --file-path my-package.tar.gz -w
```

`bk package push` uploads files to Buildkite Package Registries with a Buildkite API token (`write_packages`). Use native clients for Docker images, npm, and third-party registries.

> For OIDC in Buildkite jobs, see [OpenID Connect](https://buildkite.com/docs/pipelines/security/oidc).

## Raw API Access

```bash
# REST GET build metadata (organization inferred from config)
bk api '/pipelines/example-pipeline/builds/420?exclude_jobs=true&exclude_pipeline=true'

# REST POST
bk api --method POST /pipelines --data '{
  "name": "New Pipeline",
  "repository": "git@github.com:org/repo.git",
  "configuration": "steps:\n  - command: echo ready"
}'

# REST PUT
bk api --method PUT /clusters/CLUSTER_UUID --data '{ "name": "My Updated Cluster" }'

# Request body from stdin
cat pipeline.json | bk api /pipelines --data -

# Query parameters from fields (fields alone default to POST unless paginating)
bk api /builds -X GET -f state=running -f branch=main --jq '.[] | {number, state}'

# Creates a build. Nested fields: key[sub]=value sets an object, key[]=value appends to an array.
# Quote bracket keys so the shell does not glob them; use -F only for real booleans and integers
bk api /pipelines/example-pipeline/builds -f commit=HEAD -f branch=main \
  -f 'env[DEPLOY]=1' -f 'meta_data[ticket]=123' -F clean_checkout=true

# Every page; REST pages that are JSON arrays merge into one array
bk api /pipelines --paginate

# Rate-limit and other response headers
bk api /v2/user --include

# Test Engine endpoint (paths that start with /suites use it automatically)
bk api --analytics /suites

# GraphQL from a file, with variables. {org} is replaced in the endpoint and in -F values,
# but not in -f values, --data, --input, or @file contents
bk api graphql -F query=@get_build.graphql -F slug={org}/example-pipeline/420

# GraphQL pagination
bk api graphql --paginate -F query='
  query($endCursor: String) {
    organization(slug: "{org}") {
      pipelines(first: 100, after: $endCursor) {
        pageInfo { hasNextPage endCursor }
        edges { node { slug } }
      }
    }
  }' --jq '.data.organization.pipelines.edges[].node.slug'

# GraphQL pages kept as objects, wrapped in one JSON array (the file holds the literal org slug)
bk api graphql --paginate --slurp -F query=@pipelines.graphql
```

The response body goes to stdout unchanged. JSON is indented only on a terminal, so piped output is compact. `--include` adds the status line and headers, such as rate-limit headers.

An HTTP error writes the error body to stdout and a summary to stderr, and exits 1. A GraphQL response with an `errors` array also exits 1, after the full response (including partial `data`) is written. Check the exit code; output on stdout does not mean success.

GraphQL `--paginate` needs a `$endCursor` variable and `pageInfo { hasNextPage endCursor }`. The first `pageInfo` in the response is used, so select it before nested connections. REST endpoints that return the cursor in the body (`links.next`) instead of a `Link` header need manual paging.

The endpoint is a path in the configured organization (`/pipelines`), a path from the API root (`/v2/user`), a full URL on the configured REST API host (such as a `url` from an earlier response), or `graphql`. Full URLs on other hosts are refused, because the token goes with every request.

These flags apply from v3.73.0. Earlier versions have only `--method`, `--data`, `--headers`, `--analytics`, and `--file` (short `-f`).

| Flag | Short | Default | Description |
|------|-------|---------|-------------|
| `--method` | `-X` | `GET`, or `POST` with a body or non-paginated fields | REST method; GraphQL uses POST |
| `--raw-field` | `-f` | — | `key=value` parameter sent as a string (repeatable) |
| `--field` | `-F` | — | `key=value` parameter; converts `true`, `false`, `null`, integers; `@file` reads a file, `@-` reads stdin (repeatable) |
| `--headers` (alias `--header`) | `-H` | — | Request header (repeatable) |
| `--data` | `-d` | — | Request body sent unchanged; `-` reads stdin |
| `--input` | — | — | File sent as the request body; `-` reads stdin; fields go in the query string |
| `--paginate` | — | `false` | Request every page: REST follows the `Link` header (GET only), GraphQL follows `pageInfo.endCursor`. Array pages merge into one array unless `--include` is set |
| `--slurp` | — | `false` | With `--paginate`, write one JSON array that holds each page; not with `--jq` or `--include` |
| `--jq` | — | — | Filter the response with a jq expression; runs on each page; strings print without quotes |
| `--include` | `-i` | `false` | Write the status line and response headers before the body |
| `--silent` | — | `false` | Do not write the response body |
| `--analytics` | — | `false` | Use the Test Engine endpoint |

Rate-limited requests retry automatically. Use the global `--debug` flag to log each HTTP attempt and retry. `--file` remains as a hidden alias for `graphql -F query=@file`.

> For comprehensive REST and GraphQL API documentation (endpoints, mutations, pagination, webhooks), see the **buildkite-api** skill.

## Browse

```bash
bk browse                        # open the current pipeline, filtered to the branch
bk browse 420                    # open a specific build
bk browse 420 -n                 # print the URL instead of opening a browser
bk browse -s                     # open the pipeline settings page
bk browse --all-branches         # builds list without a branch filter
```

## Users

```bash
bk user invite alice@example.com bob@example.com
```

Creates and sends invitations with the `member` role. Membership and access begin only after acceptance or provisioning, when normal default-team assignments apply.

## Skills

`bk skill` installs Buildkite skills from `github.com/buildkite/skills` into a coding agent's skills directory.

```bash
bk skill add buildkite-api                 # auto-detects .claude or .cursor
bk skill add buildkite-api --agent claude
bk skill add buildkite-api --global        # install into ~/.claude or ~/.cursor
bk skill add buildkite-api --path ~/.amp/skills   # custom directory (Amp, Pi, …)
bk skill update buildkite-api
bk skill delete buildkite-api
```

## Pipeline Initialization

```bash
bk init     # scaffold a starter pipeline.yaml in the current directory
```

> For pipeline YAML syntax, step types, and configuration patterns, see the **buildkite-pipelines** skill.
