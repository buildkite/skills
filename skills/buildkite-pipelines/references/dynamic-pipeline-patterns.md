# Dynamic Pipeline Patterns

Patterns for generating pipeline steps at runtime that go beyond the basic monorepo and `if_changed` patterns covered in `references/advanced-patterns.md`. This reference focuses on fan-out/fan-in, SDK-based generation, runtime decision-making, and finalizer patterns.

For monorepo change detection, basic `if_changed`, and matrix builds, see `references/advanced-patterns.md`.
For group step behaviour in dynamic pipelines, see `references/group-steps.md`.
For common failure modes, see `references/dynamic-pipeline-troubleshooting.md`.

## Contents

1. [Fan-out and fan-in with depends_on](#fan-out-and-fan-in-with-depends_on)
2. [SDK-based pipeline generation](#sdk-based-pipeline-generation)
3. [The handler pattern: read state, decide, upload](#the-handler-pattern-read-state-decide-upload)
4. [Finalizer and always-run steps](#finalizer-and-always-run-steps)
5. [Branch-based routing](#branch-based-routing)
6. [Serial gate chains](#serial-gate-chains)
7. [Trigger-based fan-out for large workloads](#trigger-based-fan-out-for-large-workloads)
8. [Centralised pipeline generation](#centralised-pipeline-generation)

## Fan-out and fan-in with depends_on

Dynamic generation plus `depends_on` produces fan-out/fan-in graphs that do not fit in a single `parallelism:` step or a static matrix. The pattern: emit one step per work item with a stable `key:`, then emit a single downstream step that depends on every upstream key.

```bash
#!/bin/bash
set -euo pipefail

SERVICES="api web worker payments notifications"

echo "steps:"

# Fan out: one test step per service
for svc in $SERVICES; do
  cat <<YAML
  - label: ":test_tube: Test ${svc}"
    command: "make test -C services/${svc}"
    key: "test-${svc}"
    retry:
      automatic:
        - exit_status: -1
          limit: 2
YAML
done

# Fan in: single step that waits for every upstream key
FAN_IN_DEPS=$(for svc in $SERVICES; do echo "      - \"test-${svc}\""; done)
cat <<YAML
  - label: ":white_check_mark: All services passed"
    command: "echo 'all green'"
    key: "tests-complete"
    depends_on:
${FAN_IN_DEPS}
YAML
```

Use this instead of `wait` when some downstream work can start before every upstream finishes. `wait` blocks all prior steps; `depends_on` expresses exact dependencies, letting unrelated steps run in parallel. Combine with `allow_dependency_failure: true` on the fan-in step to report partial success rather than block.

## SDK-based pipeline generation

Any language that emits valid YAML or JSON on stdout works as a generator. Shell and Python are the most common. For type checking, IDE support, and unit-testable generators, use the [Buildkite SDK](https://github.com/buildkite/buildkite-sdk) — available for JavaScript/TypeScript, Python, Go, and Ruby.

```python
#!/usr/bin/env python3
"""Generate test steps programmatically with the Buildkite SDK."""
from buildkite_sdk import Pipeline, CommandStep

pipeline = Pipeline()

services = ["api", "web", "worker"]
retry_policy = {
    "automatic": [
        {"exit_status": -1, "limit": 2},
        {"exit_status": 143, "limit": 1},
    ]
}

# Fan out
for svc in services:
    step = CommandStep()
    step.label = f":test_tube: Test {svc}"
    step.command = [f"make test -C services/{svc}"]
    step.key = f"test-{svc}"
    step.retry = retry_policy
    pipeline.add_step(step)

# Fan in
fan_in = CommandStep()
fan_in.label = ":white_check_mark: All services passed"
fan_in.command = ["echo 'all green'"]
fan_in.key = "tests-complete"
fan_in.depends_on = [f"test-{svc}" for svc in services]
pipeline.add_step(fan_in)

print(pipeline.to_yaml())
```

Use in the pipeline:

```yaml
steps:
  - label: ":pipeline: Generate"
    command: |
      set -o pipefail
      python3 .buildkite/generate.py | buildkite-agent pipeline upload
```

Reach for the SDK when generators need:

- Dependency resolution across many steps (computing `depends_on` from a graph).
- Shared retry / timeout / queue policies applied consistently across every step.
- Conditional logic that becomes hard to read in bash heredocs.
- Unit tests for the generator itself.

Plain shell is still the right choice when the generator is short and produces a small number of steps.

## The handler pattern: read state, decide, upload

The core dynamic pipeline archetype: a step reads runtime state (meta-data, artifacts, API responses, git diff), decides what to do, and uploads the next phase of the pipeline. This pattern underpins multi-stage pipelines that adapt mid-flight.

```bash
#!/bin/bash
# .buildkite/scripts/phase2-deploy.sh
# Runs after an earlier "build" step uploaded a manifest artifact.
set -euo pipefail

# Read runtime state: what did the build produce?
buildkite-agent artifact download "build-manifest.json" . --step build
SERVICES=$(jq -er '.services | arrays | select(length > 0) | unique[] |
  if type == "string" and test("^[a-z0-9][a-z0-9_-]*\\z") then . else error("Invalid service") end' build-manifest.json)

# Read runtime state: did a previous step flag a hotfix deploy?
DEPLOY_MODE=$(buildkite-agent meta-data get "deploy-mode" --default "standard")

# Decide and generate
STEPS="steps:\n"
for svc in $SERVICES; do
  if [[ "$DEPLOY_MODE" == "hotfix" && "$BUILDKITE_BRANCH" == main && "$BUILDKITE_PULL_REQUEST" == false ]]; then
    # Hotfix: skip staging, deploy direct to production
    STEPS+="  - label: \":fire: Hotfix deploy ${svc}\"\n"
    STEPS+="    command: \"make deploy-production SERVICE=${svc}\"\n"
    STEPS+="    key: \"deploy-${svc}\"\n"
    STEPS+="    concurrency: 1\n"
    STEPS+="    concurrency_group: \"deploy/${svc}/production\"\n"
  else
    STEPS+="  - label: \":rocket: Deploy ${svc} to staging\"\n"
    STEPS+="    command: \"make deploy-staging SERVICE=${svc}\"\n"
    STEPS+="    key: \"deploy-staging-${svc}\"\n"
    STEPS+="    concurrency: 1\n"
    STEPS+="    concurrency_group: \"deploy/${svc}/staging\"\n"
  fi
done

echo -e "$STEPS" | buildkite-agent pipeline upload
```

Run this handler only in a trusted pipeline. Restrict production credentials separately. Any job in the build can change meta-data.

The inputs available to a handler step:

| Source | Use for | Access via |
|--------|---------|-----------|
| Build meta-data | Small key/value decisions set by earlier steps | `buildkite-agent meta-data get KEY` |
| Artifacts | Files produced by earlier steps (manifests, test reports) | `buildkite-agent artifact download 'path' .` |
| Environment variables | Build-level context (`BUILDKITE_BRANCH`, `BUILDKITE_MESSAGE`, …) | Shell `$VAR` |
| Git state | Changed files, tags, commit metadata | `git diff`, `git log`, `git describe` |
| External APIs | Feature flags, deployment approvals, issue tracker state | `curl`, language HTTP clients |

See the **buildkite-agent-runtime** skill for the full `meta-data` and `artifact` subcommand reference.

For test splitting, see [bktest](https://buildkite.com/docs/pipelines/speed-up-builds-with-bktest.md).

### Replace pending steps

Use `--replace` when one generator owns all pending steps. Finish generation before starting the upload:

```yaml
steps:
  - label: ":pipeline: Setup"
    command: |
      set -eu
      plan=$$(mktemp)
      trap 'rm -f "$$plan"' EXIT
      .buildkite/generate.sh > "$$plan"
      test -s "$$plan"
      buildkite-agent pipeline upload --replace < "$$plan"
```

`--replace` removes pending steps. It leaves running jobs, including the bootstrap job, in the build.

Do not use `--replace` when multiple steps each upload their own portion of the pipeline — a retry of one step would wipe steps uploaded by others.

## Finalizer and always-run steps

Use a static step with `allow_dependency_failure` for known cleanup work. Use `pre-exit` for decisions that need the command status. Hooks cannot run if the agent dies.

### Cleanup that runs even after failure

```yaml
steps:
  - label: Deploy
    command: make deploy
    key: deploy
    if: build.branch == "main" && build.pull_request.id == null
  - label: ":broom: Cleanup deploy artifacts"
    command: ".buildkite/scripts/cleanup.sh"
    key: "cleanup"
    if: build.branch == "main" && build.pull_request.id == null
    depends_on: deploy
    allow_dependency_failure: true
```

`allow_dependency_failure: true` on the cleanup step lets it run even when the deploy failed. Without it, a failed upstream step would block the cleanup.

### Fallback step when the primary step fails

```bash
#!/bin/bash
# .buildkite/hooks/pre-exit

if [[ "${BUILDKITE_COMMAND_EXIT_STATUS:-0}" != 0 ]] && \
   [[ "${BUILDKITE_STEP_KEY:-}" == "primary-deploy" ]]; then
  buildkite-agent pipeline upload <<'YAML'
steps:
  - label: ":rewind: Rollback primary deploy"
    command: "make rollback"
    depends_on: primary-deploy
    allow_dependency_failure: true
YAML
fi
```

Disable automatic retries on `primary-deploy` to avoid scheduling a rollback for an intermediate failure.

### Retry on different infrastructure (OOM, spot preemption)

Built-in automatic retries use the same queue. Reserve the key `memory-test` for one trusted, repeatable command. Do not use a parallel or matrix step. Disable automatic retries on the original step:

```yaml
steps:
  - key: memory-test
    command: python3 tests/test_memory.py
    retry:
      automatic: false
```

Run the test process directly. GNU Make returns 2 for a failed recipe, hiding status 137. Use a `pre-exit` hook to upload a fallback on a larger queue:

```bash
#!/bin/bash
# .buildkite/hooks/pre-exit
set -euo pipefail

if [[ "${BUILDKITE_STEP_KEY:-}" == memory-test &&
      "${BUILDKITE_COMMAND_EXIT_STATUS:-}" == 137 && "${OOM_FALLBACK:-}" != 1 ]]; then
  jq -n '{steps: [{
    label: (":repeat: Retry " + env.BUILDKITE_LABEL + " (memory-optimised)"),
    command: env.BUILDKITE_COMMAND,
    env: {OOM_FALLBACK: "1"},
    agents: {queue: "memory-optimised"},
    retry: {automatic: [{exit_status: 137, limit: 1}]}
  }]}' | buildkite-agent pipeline upload --no-interpolation
fi
```

`OOM_FALLBACK` prevents another upload. `limit: 1` caps retries of that step only. `jq` preserves quotes and newlines. `--no-interpolation` keeps runtime variables in the command.

Use this hook only for trusted, repeatable commands that need no step-specific plugins or secrets. The new step does not clear the original failure. Exit 137 can also indicate a different cause of SIGKILL.

This pattern works for any infrastructure-class failure where a different queue would help. For exit code reference, see `references/retry-and-error-codes.md`. For agent hook configuration, see the [agent hooks documentation](https://buildkite.com/docs/agent/hooks).

## Branch-based routing

Generate different pipelines per branch. Common shape for repos where `main`, `release/*`, and feature branches have very different needs:

```bash
#!/bin/bash
set -euo pipefail

BRANCH="$BUILDKITE_BRANCH"
if [[ "${BUILDKITE_PULL_REQUEST:-false}" != false ]]; then BRANCH=pr; fi

case "$BRANCH" in
  main)
    cat <<'YAML' | buildkite-agent pipeline upload
steps:
  - group: ":test_tube: Tests"
    key: "tests"
    steps:
      - label: ":rspec: Unit"
        command: "make test-unit"
        key: "unit"
      - label: ":earth_americas: Integration"
        command: "make test-integration"
        key: "integration"
  - wait
  - group: ":rocket: Deploy"
    key: "deploy"
    steps:
      - label: ":rocket: Deploy staging"
        command: "make deploy-staging"
        key: "deploy-staging"
      - wait
      - label: ":rocket: Deploy production"
        command: "make deploy-production"
        key: "deploy-prod"
        concurrency: 1
        concurrency_group: "deploy/production"
YAML
    ;;
  release/*)
    cat <<'YAML' | buildkite-agent pipeline upload
steps:
  - label: ":test_tube: Full test suite"
    command: "make test-all"
    key: "full-tests"
    parallelism: 10
  - wait
  - block: ":shipit: Approve release"
    key: "approve"
  - wait
  - label: ":rocket: Deploy production"
    command: "make deploy-production"
    depends_on: "approve"
    concurrency: 1
    concurrency_group: "deploy/production"
YAML
    ;;
  *)
    # PR and feature branches: just lint and test
    cat <<'YAML' | buildkite-agent pipeline upload
steps:
  - label: ":lint-roller: Lint"
    command: "make lint"
    key: "lint"
  - label: ":rspec: Tests"
    command: "make test"
    key: "tests"
YAML
    ;;
esac
```

Use `<<'YAML'` (quoted heredoc) to prevent shell expansion of `$` characters in the YAML. Use `<<YAML` (unquoted) only when shell variable expansion in the template is intentional.

This pattern is the upgrade path when `if: build.branch == "main"` filters on individual steps become unreadable or when per-branch step counts diverge enough that one static pipeline can't express them cleanly.

## Serial gate chains

Chain multiple phases, where each phase generates the next based on its output. Useful when later steps genuinely depend on what earlier steps produced — not just their success.

Phase 1 builds and uploads a manifest:

```yaml
# .buildkite/pipeline.yml — phase 1
steps:
  - label: ":hammer: Build"
    command: "make build && test -s dist/manifest.json && buildkite-agent artifact upload 'dist/*'"
    key: "build"
  - wait
  - label: ":test_tube: Generate test plan"
    command: |
      set -o pipefail
      .buildkite/generate-tests.sh | buildkite-agent pipeline upload
    key: "gen-tests"
```

Phase 2 reads the manifest and emits per-component test steps plus a deploy gate:

```bash
#!/bin/bash
# .buildkite/generate-tests.sh — phase 2
set -euo pipefail

# Download the build manifest to see what was built
buildkite-agent artifact download "dist/manifest.json" . --step build
COMPONENTS=$(jq -er '.components | arrays | select(length > 0) | unique[] |
  if type == "string" and test("^[a-z0-9][a-z0-9_-]*\\z") then . else error("Invalid component") end' dist/manifest.json)

STEPS="steps:\n"
for component in $COMPONENTS; do
  STEPS+="  - label: \":test_tube: Test ${component}\"\n"
  STEPS+="    command: \"make test-${component}\"\n"
  STEPS+="    key: \"test-${component}\"\n"
done

# Gate for deployment
STEPS+="  - wait\n"
STEPS+="  - block: \":shipit: Deploy?\"\n"
STEPS+="    key: \"deploy-gate\"\n"
STEPS+="    if: build.branch == \"main\" && build.pull_request.id == null\n"
STEPS+="  - wait\n"
STEPS+="  - label: \":rocket: Deploy\"\n"
STEPS+="    command: \"make deploy\"\n"
STEPS+="    if: build.branch == \"main\" && build.pull_request.id == null\n"
STEPS+="    concurrency: 1\n"
STEPS+="    concurrency_group: \"deploy/production\"\n"

printf '%b' "$STEPS"
```

Each phase has full access to what prior phases produced (artifacts, meta-data, API state), so the pipeline shape can adapt mid-flight. Pair with `--replace` on the bootstrap step only when a single uploader owns the entire downstream pipeline.

## Trigger-based fan-out for large workloads

Workloads that exceed a single build's limits can fan out across separate builds using trigger steps:

```bash
#!/bin/bash
set -euo pipefail

paths=$(git diff --name-only -z --no-renames HEAD~1 HEAD -- services/ | jq -Rs 'split("\u0000")')
plan=$(jq -c '{steps: (map(split("/") | select(length > 2) | .[1]) | unique | map(
  if test("^[a-z0-9][a-z0-9_-]*\\z") then {
    trigger: ("service-" + . + "-tests"),
    label: (":rocket: Test " + .),
    build: {branch: env.BUILDKITE_BRANCH, commit: env.BUILDKITE_COMMIT}
  } else error("Invalid service") end
))}' <<< "$paths")
if jq -e '.steps | length > 0' <<< "$plan" >/dev/null; then
  buildkite-agent pipeline upload --no-interpolation <<< "$plan"
fi
```

Each triggered build has its own upload and job limits. A monorepo with 20 services × 100 steps each would need 2,000 jobs in one build — with triggers, the parent build has only 20 trigger steps and each service build handles its own 100 steps independently.

## Centralised pipeline generation

Large organisations often centralise generator logic so every team gets consistent pipeline patterns:

```text
infra-repo/
├── pipeline-generator/
│   ├── generate.py          # Main generator
│   ├── templates/
│   │   ├── standard.yml     # Standard test + deploy
│   │   ├── monorepo.yml     # Monorepo with change detection
│   │   └── ml-training.yml  # ML training pipeline
│   └── config/
│       └── defaults.yml     # Org-wide defaults (retry, queues, timeouts)
```

Each service repo's `.buildkite/pipeline.yml` calls the centralised generator:

```yaml
steps:
  - label: ":pipeline: Generate"
    command: |
      set -euo pipefail
      infra=$$(mktemp -d)
      trap 'rm -rf "$$infra"' EXIT
      git clone git@github.com:example-org/infra-repo.git "$$infra"
      python3 "$$infra/pipeline-generator/generate.py" \
        --config .buildkite/service-config.yml \
        | buildkite-agent pipeline upload
```

The centralised generator applies org-wide defaults (retry policies, queue targeting, timeout limits) while letting each service override specifics. This pattern prevents every team from independently rediscovering the same pitfalls.

## Mutating in-flight builds and schedules via the GraphQL API

`pipeline upload` is the standard way a running build adds steps to itself. For changes to objects outside the immediate build (a pipeline's schedule, a pipeline's settings, another pipeline's state), the [GraphQL API](https://graphql.buildkite.com/v1) is the right tool. A generator step calls a mutation, the API persists the change, and the next scheduled run picks it up.

The `pipelineScheduleUpdate` mutation accepts `id` (required), and any of `branch`, `commit`, `cronline`, `enabled`, `env`, `label`, `message`. Use it for self-modifying schedules (a build that decides whether the next scheduled run should fire, run on a different branch, or carry different env), or for adaptive cadence (back off the schedule when builds keep passing, tighten it when they keep failing).

```python
#!/usr/bin/env python3
"""Disable a pipeline schedule from a build that decided it shouldn't run again."""
import os
import requests

TOKEN = os.environ["BUILDKITE_GRAPHQL_TOKEN"]
SCHEDULE_ID = os.environ["TARGET_SCHEDULE_ID"]

mutation = """
mutation DisableSchedule($input: PipelineScheduleUpdateInput!) {
  pipelineScheduleUpdate(input: $input) {
    pipelineSchedule {
      id
      enabled
      cronline
    }
  }
}
"""

response = requests.post(
    "https://graphql.buildkite.com/v1",
    headers={
        "Authorization": f"Bearer {TOKEN}",
        "Content-Type": "application/json",
    },
    json={
        "query": mutation,
        "variables": {"input": {"id": SCHEDULE_ID, "enabled": False}},
    },
    timeout=30,
)
response.raise_for_status()
result = response.json()
if result.get("errors") or result["data"]["pipelineScheduleUpdate"]["pipelineSchedule"]["enabled"] is not False:
    raise SystemExit("Schedule update failed")
print("Schedule disabled")
```

The token needs the **Enable GraphQL API Access** permission, granted on the user's API access tokens page. Store it as a cluster secret or pipeline-level secret rather than checking it into the repo. See the **buildkite-api** skill for the full GraphQL surface and pagination patterns, and the [Buildkite Secrets documentation](https://buildkite.com/docs/pipelines/security/secrets/buildkite-secrets) for cluster-scoped secret storage.

## See also: cross-cluster triggers via Rules

For cases where a generated trigger step needs to start a build in a different cluster (an ephemeral E2E queue, a dedicated security-sensitive cluster), the default behaviour is to reject the trigger with `Builds can only be triggered between pipelines in the same cluster`. Buildkite's [Rules feature](https://buildkite.com/docs/pipelines/security/clusters/rules) covers this, by allowing one pipeline to trigger another across clusters when a `pipeline.trigger_build.pipeline` rule matches. Rules is currently in early access and enabled per organisation by Buildkite Support.

## Further Reading

- [Dynamic pipelines overview](https://buildkite.com/docs/pipelines/configure/dynamic-pipelines.md)
- [`pipeline upload` CLI reference](https://buildkite.com/docs/agent/v3/cli-pipeline.md)
- [Buildkite SDK](https://github.com/buildkite/buildkite-sdk)
- [Agent hooks](https://buildkite.com/docs/agent/v3/hooks.md)
- [Build meta-data](https://buildkite.com/docs/pipelines/configure/build-meta-data.md)
- [GraphQL API overview](https://buildkite.com/docs/apis/graphql-api.md)
- [Cluster Rules](https://buildkite.com/docs/pipelines/security/clusters/rules.md)
