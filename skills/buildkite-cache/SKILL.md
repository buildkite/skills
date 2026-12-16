---
name: buildkite-cache
description: >
  This skill should be used when the user asks to "set up Buildkite Cache",
  "cache dependencies between builds", "speed up builds with caching",
  "write a .buildkite/cache.yml", "configure cache keys", "add cache
  fallbacks", or "save and restore caches in a Buildkite job".
  Also use when the user mentions buildkite-agent cache save, buildkite-agent
  cache restore, .buildkite/cache.yml, cache_key, target_paths, fallback_limit,
  checksum cache keys, cache registries, or BUILDKITE_AGENT_CACHE_STORE_URL.
---

# Buildkite Cache

Buildkite Cache is file-based caching built into the agent: `buildkite-agent cache save` and `buildkite-agent cache restore` archive and restore directories between builds, keyed by a structured cache key defined in `.buildkite/cache.yml`. This skill covers the configuration format, cache key and fallback semantics, the CLI commands, and storage setup.

> Use clustered agents running Buildkite agent v4.0.3 or later. Hosted agents receive a cache store automatically. Configure a shared store for self-hosted agents (see Storage below).

> For the `cache` Buildkite plugin, the pipeline-level `cache:` key, and hosted agent cache volumes, see the **buildkite-pipelines** skill. Those are separate caching mechanisms; Buildkite Cache does not read the pipeline `cache:` attribute.

## Quick Start

Define caches in `.buildkite/cache.yml` at the repository root:

```yaml
caches:
  - name: node
    cache_key:
      - node
      - { agent: os }
      - { agent: arch, fallback_limit: true }
      - { checksum: package-lock.json }
    target_paths:
      - .npm-cache/_cacache
```

Call the commands inside a job step — nothing runs automatically:

```yaml
steps:
  - label: ":nodejs: Test"
    command: |
      set -e
      buildkite-agent cache restore --name node
      npm ci --cache .npm-cache
      buildkite-agent cache save --name node
      npm test
```

Use a job-private checkout. Point npm at `.npm-cache` and save only its download cache (`_cacache`), not debug logs or a shared `~/.npm`. Ignore `.npm-cache/` in version control. `npm ci` deletes `node_modules` before installing, so caching it directly is wasted work. A cold install populates the download cache. When the lockfile changes, `fallback_limit` on `arch` lets restore reuse downloads for the same OS and architecture, then save under the new checksum. Always run the installer, even on a hit.

Run `cache save` immediately after the step that produces the cached paths. Save checks for an existing entry first and skips the upload when the key already exists, so calling it on every build is cheap.

## Cache Configuration File

The commands read `.buildkite/cache.yml` or `.buildkite/cache.yaml` (exactly one must exist — two is an error), or an explicit path from `--cache-config-file` / `BUILDKITE_CACHE_CONFIG_FILE`.

Each entry under `caches:` defines one named cache:

| Field | Required | Constraints |
|-------|----------|-------------|
| `name` | yes | Letters, numbers, and underscores only (`^[a-zA-Z0-9_]+$`) |
| `cache_key` | yes | Ordered, non-empty list of key parts; at most one part may set `fallback_limit: true` |
| `target_paths` | yes | Non-empty set of files or directories to cache; order-insensitive, no duplicates; must not be `~`, `.`, or `/` themselves |

### Cache key parts

`cache_key` is an ordered list. Each part is one of:

| Part | Resolves to |
|------|-------------|
| `some-literal` | The literal string itself — use for a version prefix like `v1` |
| `{ agent: os }` | Agent operating system (`linux`, `darwin`, `windows`) |
| `{ agent: arch }` | Agent CPU architecture (`amd64`, `arm64`) |
| `{ agent: branch }` | `BUILDKITE_BRANCH` |
| `{ agent: pipeline }` | `BUILDKITE_PIPELINE_SLUG` |
| `{ agent: step }` | `BUILDKITE_STEP_KEY` (falls back to `BUILDKITE_STEP_ID`) |
| `{ env: SOME_VAR }` | Export a non-empty value before both commands. Never put secrets in keys |
| `{ checksum: package-lock.json }` | SHA-256 over the matched file contents |
| `{ checksum: [go.sum, "**/go.mod"] }` | One combined SHA-256 over all files matched by the paths and globs |

Checksum paths are resolved relative to the working directory and support `*`, `**`, and `?` globs. All matched files are deduplicated, sorted, and hashed into a single digest, so the part changes when any matched file changes. A literal (non-glob) path must exist and be a regular file; a checksum whose patterns match no files at all is an error.

Include `{ agent: os }` and `{ agent: arch }` in any cache holding compiled or platform-specific content (native node modules, Go build caches, gems with extensions). Omit them only for caches that are genuinely platform-independent.

### Target paths

`target_paths` may be relative to the working directory, absolute, or `~`-prefixed (home directory). Absolute paths restore to the same absolute location. At save time every target path must exist. Restore replaces each target rather than merging. Use disjoint, job-private directories: restoring into a shared path can delete another job's files. A miss leaves existing files untouched.

## Cache Keys and Fallback Matching

A cache entry is addressed by its `target_paths` set plus the resolved `cache_key` values, scoped to the registry. Registry policies can add further scopes (branch, build, or pipeline) to an entry's address and control which scope candidates restore considers — so identical paths and key values can intentionally miss across branches or pipelines under a scoped policy. Restore looks up entries in two stages:

1. **Exact match** — every key part matches. Reported as a cache hit.
2. **Fallback match** — only when a part sets `fallback_limit: true`. Drop trailing parts one at a time, stopping before the marked part. Restore the newest entry for the first matching prefix.

With no `fallback_limit`, every part is mandatory and only exact matches restore. Restore reports one of three outcomes per cache: hit, fallback used, or miss. A miss is not an error and does not fail the build.

Place the volatile part (usually the `checksum`) last, after the `fallback_limit` marker:

```yaml
cache_key:
  - v1                                  # bump to invalidate all previous entries
  - { agent: os }
  - { agent: arch, fallback_limit: true }
  - { checksum: Gemfile.lock }
```

This restores an exact match when the lockfile is unchanged, and otherwise the newest `v1` + os + arch entry as a warm starting point. Because save skips existing entries, the entry saved under an unchanged key stays as-is; a changed checksum produces a new entry.

To invalidate caches after a toolchain change that the checksum does not capture, bump a literal version part (`v1` → `v2`). Old entries expire automatically after a few days without exact-match restores.

## CLI Commands

Both commands process every cache defined in the config file by default, in parallel. Select only the caches whose inputs and targets belong to the job.

```bash
# Restore all caches defined in .buildkite/cache.yml
buildkite-agent cache restore

# Save only specific caches
buildkite-agent cache save --name node --name gems
```

Common flags:

| Flag | Default | Environment variable | Description |
|------|---------|---------------------|-------------|
| `--name` | all caches | `BUILDKITE_CACHE_NAMES` | Cache name to process; repeatable |
| `--registry` | `~` | `BUILDKITE_AGENT_CACHE_REGISTRY` | Cache registry slug; `~` selects the cluster's default registry |
| `--cache-store-url` | — | `BUILDKITE_AGENT_CACHE_STORE_URL` | Blob store URL, e.g. `s3://my-cache-bucket` |
| `--cache-config-file` | `.buildkite/cache.yml` or `.buildkite/cache.yaml` | `BUILDKITE_CACHE_CONFIG_FILE` | Path to the cache configuration file |
| `--concurrency` | `2` | `BUILDKITE_CACHE_CONCURRENCY` | Number of caches processed in parallel |
| `--cache-fail-on-error` | `false` | `BUILDKITE_AGENT_CACHE_FAIL_ON_ERROR` | Fail on per-cache errors, not ordinary misses |
| `--force` | `false` | — | Save only: replace the entire entry without bypassing registry policy |

Behavioral guarantees to rely on:

- **Save skips existing entries by default.** Prefer a new key for new content. Reserve `--force` for intentional replacement. Concurrent saves can race; the last commit wins.
- **Misses succeed.** A missing entry, missing archive, digest mismatch, or failed archive verification counts as a miss. Write steps so they work from an empty cache.
- **Per-cache errors are best-effort by default.** A missing save target or store access failure can log a warning and exit successfully. Use `--cache-fail-on-error` to surface these in CI. Configuration loading failures and restore failures during cleanup or extraction remain fatal: targets may be partially restored.

Because nothing invokes these commands automatically, the standard placements are inline in the command step (as in Quick Start) or in repository `pre-command` / `pre-exit` hooks for pipelines with many steps sharing the same caches. A `pre-exit` hook also runs after failed steps, and because save skips existing entries, saving a partially built path can poison the key until it expires — guard hook saves with the command's exit status:

```bash
#!/bin/bash
# .buildkite/hooks/pre-exit
if [ "${BUILDKITE_COMMAND_EXIT_STATUS:-1}" -eq 0 ]; then
  buildkite-agent cache save
fi
```

## Storage and Registries

Cache entry metadata lives in a **cache registry** in Buildkite; the archived bytes live in a **cache store**. Registries are scoped to a cluster, and the default registry slug `~` resolves to the cluster's default registry — most setups never need `--registry`.

**Hosted agents:** zero configuration. The registry and cache store are provided; `buildkite-agent cache save`/`restore` work out of the box.

**Self-hosted agents:** set the same `BUILDKITE_AGENT_CACHE_STORE_URL` on every agent using the registry, in trusted agent configuration:

```bash
#!/bin/bash
# Agent-level environment hook
export BUILDKITE_AGENT_CACHE_STORE_URL="s3://my-cache-bucket/buildkite?region=us-east-1"
```

Uploads and downloads go directly between the agent and the bucket using ambient credentials (the AWS default credential chain — instance profile, IRSA, or environment variables). Buildkite never receives the cached bytes and issues no storage credentials. Grant agents `s3:GetObject` and `s3:PutObject` on the bucket (these also authorize the self-copy the agent performs to refresh object timestamps). `file:///some/path` URLs work for local testing. Blob lifecycle in the bucket is the operator's responsibility — add an S3 lifecycle rule keyed on last-modified time. The agent refreshes last-modified on restore to keep hot blobs alive, but the refresh is best-effort: failures are ignored and objects over S3's 5 GB CopyObject limit cannot be refreshed, so a lifecycle rule can still expire a regularly restored large cache. Size lifecycle windows generously.

The default unrestricted registry policy shares matching entries across the cluster. Configure **save and restore policies** on the registry, not in `.buildkite/cache.yml`. Never let untrusted jobs write entries trusted jobs restore. Branch names alone are not a trust boundary: forks can use the same names. Isolate store credentials too, since direct bucket access bypasses registry rules. Never cache secrets. Entries expire three days after creation or the last exact restore; fallback restores refresh neither registry expiry nor S3 retention.

## Common Mistakes

| Mistake | What happens | Fix |
|---------|-------------|-----|
| Cache name with hyphens (`node-modules`) | Validation error — names allow only letters, numbers, and underscores | Use `node_modules` or `node` |
| Both `.buildkite/cache.yml` and `.buildkite/cache.yaml` exist | Error: "found multiple cache configuration files" | Keep exactly one |
| Running `cache save` before the target path exists | No entry is saved, even if the command exits successfully | Run save after the install/build step that creates the path |
| Expecting `cache save` to update an existing entry | Save skips silently ("Cache already exists"); stale content persists | Make content changes flow into the key via a `checksum` part, or bump a literal version part |
| Expecting the pipeline-level `cache:` key or cache plugin to drive these commands | Nothing happens — they are separate systems; the commands read only `.buildkite/cache.yml` | Define caches in `.buildkite/cache.yml` and invoke `buildkite-agent cache restore`/`save` explicitly |
| No `fallback_limit` on any key part | Any lockfile change is a total miss and a full cold install | Set `fallback_limit: true` on the last stable part (usually `arch`) so the checksum becomes optional for fallback |
| Failing the step when restore reports a miss | Builds break on cold caches, which are normal | Treat a miss as a slow path, never an error; write steps to work from empty |
| Caching platform-specific content without `{ agent: os }`/`{ agent: arch }` in the key | A cache saved on linux/amd64 restores onto darwin/arm64 and breaks the build | Include os and arch parts for any compiled or native content |

## Additional Resources

### Reference Files
- **`references/configuration-reference.md`** — Complete key-part semantics, checksum globbing rules, store URL options (S3 query parameters), environment variables, and save/restore lifecycle details

### Examples
- **`examples/cache.yml`** — Multi-language cache configuration (Node.js, Ruby, Go) with fallbacks

## Further Reading

- [Buildkite Cache](https://buildkite.com/docs/pipelines/configure/cache) — prerequisites, storage, and registry policies
- [Agent cache commands](https://buildkite.com/docs/agent/cli/reference/cache) — current flags and exit behavior
- [Caching best practices](https://buildkite.com/docs/pipelines/best-practices/caching) — overview of all Buildkite caching mechanisms
- [Buildkite hosted agents](https://buildkite.com/docs/agent/buildkite-hosted) — hosted agent setup
- [Cache volumes](https://buildkite.com/docs/agent/buildkite-hosted/cache-volumes) — the separate hosted-agent volume caching mechanism
