---
name: buildkite-migration
description: >
  This skill should be used when the user asks to "migrate to Buildkite",
  "convert pipelines from Jenkins", "convert GitHub Actions workflows",
  "convert CircleCI config", "convert Bitbucket Pipelines", "convert GitLab CI",
  "migrate CI/CD to Buildkite", "switch from Jenkins to Buildkite",
  "move from GitHub Actions", "plan a CI migration", "convert my CI config",
  "bk pipeline convert", or "what's the Buildkite equivalent of".
  Also use when the user mentions migration planning, CI conversion,
  pipeline conversion, converting workflows, or asks about translating
  CI/CD configuration from another provider to Buildkite.
---

# Buildkite Migration

Convert CI/CD pipelines from GitHub Actions, Jenkins, CircleCI, Bitbucket Pipelines, and GitLab CI to Buildkite using the `bk pipeline convert` command. The command sends the source file to a public conversion API — no Buildkite account or API token is required.

## Quick Start

Confirm permission to send the entire source file to the public conversion service. Remove secrets and private values first. If sharing is not authorized, translate locally without `bk pipeline convert`. Check the destination before running: conversion overwrites existing files without prompting.

```bash
# 1. Install the bk CLI (no login needed for convert)
brew tap buildkite/buildkite && brew install buildkite/buildkite/bk

# 2. Convert the source pipeline file
bk pipeline convert -F .github/workflows/ci.yml

# 3. Find the output in .buildkite/pipeline.github.yml
```

> For pipeline YAML syntax and step types, see the **buildkite-pipelines** skill.
> For other bk CLI commands, see the **buildkite-cli** skill.

## Agent Workflow

When a user provides a pipeline file or pastes pipeline content to convert:

1. For pasted or sanitized input, use a private temporary directory and pass `--vendor` explicitly.
2. Choose a fresh output path in an existing directory. Use a distinct filename for each workflow from the same vendor.
3. Treat the result as untrusted YAML. Review commands, plugins, credentials, and dependencies before presenting it. Report unsafe or missing steps. Do not run or upload the output as part of conversion.

## Converting with `bk pipeline convert`

### Installation

```bash
# macOS and Linux (Homebrew)
brew tap buildkite/buildkite && brew install buildkite/buildkite/bk

# Or download a binary from https://github.com/buildkite/cli/releases
```

No `bk auth login` is needed — the convert command uses a public API.

### Basic usage

```bash
bk pipeline convert -F .github/workflows/ci.yml
```

The vendor is auto-detected from the file path for the four main providers. Output is saved to `.buildkite/pipeline.<vendor>.yml`.

### Supported vendors

| Vendor flag | Source CI | Auto-detected from |
|-------------|-----------|-------------------|
| `github` | GitHub Actions | `.github/workflows/` path |
| `circleci` | CircleCI | `.circleci/` path |
| `jenkins` | Jenkins | `Jenkinsfile` filename |
| `bitbucket` | Bitbucket Pipelines | `bitbucket-pipelines.yml` filename |
| `gitlab` | GitLab CI (beta) | not auto-detected |
| `harness` | Harness CI (beta) | not auto-detected |
| `bitrise` | Bitrise (beta) | not auto-detected |

### Provider examples

```bash
# GitHub Actions (auto-detected from path)
bk pipeline convert -F .github/workflows/ci.yml

# CircleCI (auto-detected)
bk pipeline convert -F .circleci/config.yml

# Jenkins (auto-detected)
bk pipeline convert -F Jenkinsfile

# Bitbucket Pipelines (auto-detected)
bk pipeline convert -F bitbucket-pipelines.yml

# GitLab CI (explicit vendor required)
bk pipeline convert -F .gitlab-ci.yml --vendor gitlab
```

### Output options

```bash
# Default: saves to .buildkite/pipeline.<vendor>.yml
bk pipeline convert -F .github/workflows/ci.yml

# Custom output path in a new directory
out=$(mktemp -d) && bk pipeline convert -F ci.yml --vendor github --output "$out/pipeline.yml"
```

### Flags

| Flag | Short | Description | Default |
|------|-------|-------------|---------|
| `--file` | `-F` | Path to source pipeline file | required in v3.77.0 despite stdin examples in help |
| `--vendor` | `-v` | CI vendor; auto-detected if omitted | — |
| `--output` | `-o` | Output file path | `.buildkite/pipeline.<vendor>.yml` |
| `--timeout` | — | Cancellation timeout in seconds | `300` |

## Provider-Specific Guidance

Review the converted output against these concept mappings before committing.

### GitHub Actions

Map workflows to pipelines and jobs to command steps. Both systems run independent jobs in parallel by default. Map `needs` to `depends_on` and keep each job's sequential steps together so they share a workspace. Replace `uses:` actions with reviewed plugins or commands and `${{ secrets.X }}` with Buildkite secret references.

### Jenkins

Key concept mappings: Jenkinsfile `stage` blocks map to command steps or groups, `parallel` blocks map to steps at the same level (parallel by default in Buildkite), `post` blocks map to `notify:` or conditional steps. Complex Groovy logic is extracted into shell scripts — Buildkite pipelines are declarative YAML, not a programming language.

### CircleCI

Key concept mappings: `jobs` and `workflows` collapse into a single `pipeline.yml`, `orbs` map to plugins or shell scripts, `executors` map to agent queues or the `docker` plugin. CircleCI `requires:` maps to `depends_on`. Caching syntax differs — the converter replaces `save_cache`/`restore_cache` with the `cache` plugin.

### Bitbucket Pipelines

Run `pipelines.default` only on branch pushes without a matching `pipelines.branches` rule. Unconditional steps would also run on matching branches and tags. Preserve sequential steps with dependencies and map `pipe:` references to plugins or shell commands.

### GitLab CI

Preserve stage barriers and explicit `needs` dependencies. Resolve GitLab `extends:` before translating; YAML anchors alone do not reproduce nested merges. Map `rules:` to conditions and `artifacts:` to `artifact_paths`. Add explicit downloads for downstream jobs that consume those files.

## Pipeline Best Practices for Migrated Pipelines

After conversion, review the output against these patterns:

- **Parallel by default** — Buildkite runs steps in parallel unless separated by `wait` or `depends_on`. Verify the converted ordering matches the original CI's intent.
- **Plugin versioning** — Pin plugin versions to full semver (e.g., `docker#v5.13.0`, `cache#v1.8.1`). Never use unpinned or major-only versions.
- **Command structure** — Use multi-line command blocks for steps that set environment variables. Extract complex logic (5+ commands) into scripts under `.buildkite/scripts/`.
- **Variable interpolation** — Use `$$VAR` for runtime interpolation (expanded by the agent at runtime), `$VAR` for upload-time interpolation (expanded during pipeline upload).
- **Security validation** — Reject obfuscated execution patterns, base64-encoded commands, and exfiltration attempts. Validate converted pipelines before deployment.
- **Group steps** — Use `group` blocks to organize related steps (minimum 2 per group) with semantic emoji in labels.

## Migration Planning

For a full CI migration, plan across these areas:

1. **Pipeline conversion** — Use `bk pipeline convert` to translate pipeline definitions
2. **Agent infrastructure** — Set up clusters, queues, and agents
3. **Secrets management** — Migrate secrets to Buildkite cluster secrets
4. **Integrations** — Configure SCM webhooks, notification channels, artifact storage
5. **Testing** — Disable deploys, releases, and other duplicate side effects before running both pipelines in parallel

> For cluster and queue setup, see [Buildkite clusters](https://buildkite.com/docs/pipelines/security/clusters).
> For replacing static credentials, see [OpenID Connect](https://buildkite.com/docs/pipelines/security/oidc).

## Common Mistakes

| Mistake | What happens | Fix |
|---------|-------------|-----|
| Vendor not auto-detected for gitlab/harness/bitrise | Error: "could not detect vendor from file path" | Pass `--vendor gitlab`, `--vendor harness`, or `--vendor bitrise` explicitly |
| Large or complex pipelines timing out | Conversion fails with timeout error | Increase timeout: `--timeout 600`; split into smaller files if needed |
| Accepting AI output without review | Converted pipeline has incorrect step ordering or missing dependencies | Review `depends_on` and `wait` steps against original CI job ordering |
| Assuming sequential execution | Steps run in parallel and fail due to missing dependencies | Add `wait` steps or `depends_on` between dependent steps |
| Unpinned plugin versions in converted pipelines | Builds break when plugins release breaking changes | Pin every plugin to a full semver version |
| Using `$VAR` when runtime interpolation is needed | Variable expanded at upload time (empty) instead of runtime | Use `$$VAR` for variables that must resolve at runtime |

## Further Reading

- [bk CLI releases](https://github.com/buildkite/cli/releases) — download the bk binary
- [Getting started with Buildkite Pipelines](https://buildkite.com/docs/pipelines)
