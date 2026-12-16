# API usage patterns

Set `BUILDKITE_API_TOKEN` from a secret store. Start each Bash script with this helper. It restricts authenticated pagination to the REST API, disables curl URL globbing, and keeps the bearer token out of command arguments.

```bash
set +x
set -euo pipefail
bk_rest() {
  [[ $1 == https://api.buildkite.com/v2/* ]] || return 1
  curl -q -gfsS --max-time 30 -H @- "$@" <<<"Authorization: Bearer ${BUILDKITE_API_TOKEN:?}"
}
```

## Inventory organization API posture

Read API controls, pipeline defaults, and recent administrative activity before proposing an organization-level mutation. These are independent resources, not one transaction. Call each endpoint only when its scope, permission, and plan requirements are available.

API settings and pipeline settings require organization admin and `read_organization_settings`. Audit Events additionally require Enterprise and `read_audit_events`.

```bash
org="my-org"
base="https://api.buildkite.com/v2/organizations/$org"

# Run these settings reads independently when authorized.
bk_rest "$base/api-settings" | jq .
bk_rest "$base/pipeline-settings" | jq .

# Run the Audit Events read independently when authorized.
next="$base/audit_events"
while [ -n "$next" ]; do
  page=$(bk_rest "$next")
  jq -c '.items[]' <<<"$page"
  next=$(jq -r '.links.next // empty' <<<"$page")
done
```

Do not write either settings resource from this inventory loop. Review feature-gated fields and lockout risk before any API allowlist change.

## Create a pipeline with the required repository checks

Require `write_pipelines` and pipeline access for creation. When the user supplies a repository URL and only needs a pipeline, skip repository discovery and create directly.

```bash
org="my-org"
cluster_id="CLUSTER_UUID"
repository_url="git@github.com:my-org/my-repo.git"
default_branch="main"
base="https://api.buildkite.com/v2/organizations/$org"

payload=$(jq -n \
  --arg repository "$repository_url" \
  --arg cluster_id "$cluster_id" \
  --arg default_branch "$default_branch" '{
  name: "My Repository",
  cluster_id: $cluster_id,
  repository: $repository,
  default_branch: $default_branch,
  configuration: "steps:\n  - label: Test\n    command: make test"
}')

bk_rest "$base/pipelines" --no-fail --fail-with-body -H "Content-Type: application/json" \
  -d "$payload" | jq -e 'if .slug then {slug, web_url, repository} else error(.message // "Create failed") end'
```

Pipeline creation validates and mutates in one request; no REST dry run exists.

Default to YAML `configuration`. Use `pipeline_template_uuid` when a template has been selected, and use visual `steps` only for a known legacy workflow. No public organization field reliably identifies the step mode before creation. Report a `422` validation response instead of silently retrying with a different mode.

### Verify an existing GitHub connection when the outcome depends on it

When the requested result depends on an existing GitHub connection—for example, verify access before configuring pull request builds, commit statuses, or repository webhooks—require organization admin and `read_organization_repository_connections`, then discover before creating the pipeline. Discovery supports eligible GitHub and GitHub Enterprise Server connection variants.

```bash
org="my-org"
connection_id="CONNECTION_UUID"
repository="my-org/my-repo"
base="https://api.buildkite.com/v2/organizations/$org"

repo=$(bk_rest "$base/repository_connections/$connection_id/repositories" --get \
  --data-urlencode "repository=$repository")

jq . <<<"$repo"
if [ "$(jq 'length' <<<"$repo")" -ne 1 ]; then
  printf 'Expected one repository match; refusing connection-dependent setup\n' >&2
  exit 1
fi

repository_url=$(jq -er '.[0].clone_url' <<<"$repo")
default_branch=$(jq -er '.[0].default_branch' <<<"$repo")
```

The exact repository filter is case-insensitive. Run this check in place of the `repository_url` and `default_branch` assignments above, before building the payload. Do not block ordinary pipeline creation when discovery is unsupported; explain the remaining provider or browser prerequisite instead.

## Reconcile a notification webhook safely

Require `read_notification_services`, `write_notification_services`, and organization administrator access or the **Manage Notification Services** permission. Start with inventory and provider-specific docs because list body shape and secret behavior must not be guessed.

```bash
org="my-org"
base="https://api.buildkite.com/v2/organizations/$org/services"
export WEBHOOK_URL="${WEBHOOK_URL:?Set the expected destination securely}"

next="$base"
while [ -n "$next" ]; do
  page=$(bk_rest "$next")
  jq '.items[] | select(.provider.id == "webhook" and .settings.url == env.WEBHOOK_URL)
    | {id, enabled, scope}' <<<"$page"
  next=$(jq -r '.links.next // empty' <<<"$page")
done
```

Stop if inventory fails or multiple services match. Fetch the selected service by ID without logging the raw response (it includes the webhook token), compare stable non-secret fields, then choose create, update, enable, or disable from the [notification services reference](https://buildkite.com/docs/apis/rest-api/organizations/notification-services). Never replace an omitted secret automatically and never delete a service as part of a generic reconciliation loop.

## Trigger, monitor, and diagnose a build

Require `write_builds` to create, cancel, or rebuild and `read_builds` to inspect builds. Use a bounded polling interval, stop at a terminal state, and do not rebuild automatically when the original command may have external side effects.

```bash
org="my-org"
pipeline="my-pipeline"
base="https://api.buildkite.com/v2/organizations/$org/pipelines/$pipeline/builds"

build=$(bk_rest "$base" -H "Content-Type: application/json" \
  -d '{"commit":"HEAD","branch":"main","message":"API-triggered build"}')
number=$(jq -er '.number' <<<"$build")

for ((attempt=1; attempt<=60; attempt++)); do
  state=$(bk_rest "$base/$number?exclude_jobs=true&exclude_pipeline=true" \
    | jq -er 'if .blocked then "blocked" else .state end')
  case "$state" in
    blocked) printf 'Build %s is blocked; waiting for input\n' "$number" >&2; exit 1 ;;
    passed|failed|canceled|skipped|not_run) break ;;
  esac
  sleep 10
done

case "$state" in
  passed|failed|canceled|skipped|not_run) ;;
  *) printf 'Timed out while build %s remained in state %s\n' "$number" "$state" >&2; exit 1 ;;
esac
printf 'Build %s finished in state %s\n' "$number" "$state"
[[ $state == passed ]]
```

Cancel a running build with `PUT $base/$number/cancel`; this stops every unfinished job in the build. Rebuild with `PUT $base/$number/rebuild` only when replaying the original commit, branch, environment, message, and pull request context is intended. To fetch current source-control state, create a new build instead.

### Cancel one job

The endpoint requires `write_builds`. Show the job to the user and get confirmation before the `PUT`. A `scheduled`, `reserved`, `assigned`, or `accepted` command job becomes `canceled` immediately. A `running` job moves to `canceling` and reaches `canceled` only after its agent finishes, so poll with a bound instead of treating the `200` as termination. The REST API has no force option.

| Response | Meaning | Action |
|----------|---------|--------|
| `422` `You can only cancel jobs that have started` | Job is `pending`, `waiting`, `blocked`, `limited`, finished, or already canceled | Report the state; do not retry the cancel |
| `422` `This job is already being canceled` | Job is `canceling` | Poll the job; do not resend |
| `422` ``Only `command` jobs can be canceled`` | Wait, block, input, or trigger job | Report that only command jobs can be canceled and ask the user how to proceed; do not unblock a block step, which releases downstream work |
| `422` `This job can't be canceled anymore` | Job state changed while the request was processed | Read the job state and report it |
| `403` | Token lacks `write_builds`, or the user doesn't have permission to cancel the job | Report the missing scope or permission |
| `404` | Job does not exist, is not visible, or is not in the nested route's build | Recheck the identifiers and access |

Use `read_builds` for the preview and polling. Show the target first:

```bash
org="my-org"
job="0190046e-e199-453b-a302-a21a4d649d31"
job_url="https://api.buildkite.com/v2/organizations/$org/jobs/$job"

bk_rest "$job_url" | jq -e --arg job "$job" 'select(.id == $job) | {id, type, name, step_key, state, web_url}'
```

After the user confirms, cancel and poll. A `422` body explains why the job cannot be canceled; report that message instead of retrying.

```bash
response=$(bk_rest "$job_url/cancel" --no-fail -X PUT -w '\n%{http_code}')
status=${response##*$'\n'}
body=${response%$'\n'*}
if [ "$status" != "200" ]; then
  printf 'Cancel failed with HTTP %s: %s\n' "$status" "$(jq -r '.message // .' <<<"$body")" >&2
  exit 1
fi
state=$(jq -er '.state' <<<"$body")

for ((attempt=1; attempt<=30; attempt++)); do
  [ "$state" != "canceling" ] && break
  sleep 10
  state=$(bk_rest "$job_url" | jq -er '.state')
done
printf 'Job %s is %s\n' "$job" "$state"
[[ $state == canceled ]]
```

When the build is already known, `PUT /organizations/$org/pipelines/$pipeline/builds/$build/jobs/$job/cancel` behaves the same but returns `404` if the job is not in that build. A job still `canceling` after the polling window is waiting on its agent; report it rather than canceling the build.

### Diagnose failed jobs

Require `read_builds`. This command inspects the first response page only; follow `.links.next` before treating the results as complete. Inspect signal and embedded agent context before deciding whether a retry is safe.

```bash
org="my-org"
pipeline="my-pipeline"
build="42"
base="https://api.buildkite.com/v2/organizations/$org/pipelines/$pipeline/builds/$build"

bk_rest "$base/jobs?state[]=failed&include_retried_jobs=false&per_page=100" \
  | jq '.items[] | {
      id, name, state, exit_status, signal, signal_reason,
      agent: (.agent | {os_id, arch, queue, connected_at, disconnected_at, lost_at, stopped_at})
    }'
```

Use `step_key` when every job for one step is relevant, including parallel jobs, and `group_key` for every job in a group. Apply either filter independently or combine them when both constraints are intended:

```bash
bk_rest "$base/jobs" --get \
  --data-urlencode "step_key=test" \
  --data-urlencode "group_key=verification" \
  --data-urlencode "per_page=100" | jq '.items[] | {id, name, state}'
```

Follow each `.links.next` URL as returned so filters remain applied across cursor pages. Diagnostic fields can explain failure timing but do not prove an external side effect did not occur.

### Filter artifacts when build output is needed

Require `read_artifacts`. This command inspects the first response page only; follow the HTTP `Link` header before treating the results as complete.

```bash
org="my-org"
pipeline="my-pipeline"
build="42"
base="https://api.buildkite.com/v2/organizations/$org/pipelines/$pipeline/builds/$build"

bk_rest "$base/artifacts" --get \
  --data-urlencode "state=finished" \
  --data-urlencode "path=test-results/*.xml" \
  | jq '.[] | {id, path, state, job_id}'
```

Path matching is exact unless the value contains `*`.
