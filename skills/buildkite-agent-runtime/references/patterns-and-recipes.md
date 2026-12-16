# Patterns and Recipes

Advanced usage patterns combining multiple `buildkite-agent` runtime subcommands. Each recipe shows a real-world scenario with complete, copy-pasteable code.

---

## Test failure annotation with artifact links

Only upload reports known to contain no secrets. Agent log redaction does not sanitize files or annotations.

```bash
#!/bin/bash
set -euo pipefail

# Run tests and capture output
if ! make test 2>&1 | tee test-output.txt; then
  # Upload the full test output as an artifact
  buildkite-agent artifact upload "test-output.txt"

  buildkite-agent annotate --style "error" --context "test-failures" <<'EOF'
## :x: Test command or output capture failed

Full output: <a href="artifact://test-output.txt">test-output.txt</a>
EOF
  exit 1
fi

# Success annotation
buildkite-agent annotate ":white_check_mark: All tests passed" \
  --style "success" --context "test-failures"
```

**Pipeline YAML:**

```yaml
steps:
  - label: ":test_tube: Tests"
    command: ".buildkite/scripts/test-with-annotations.sh"
```

---

## Progressive annotation with parallel jobs

Each parallel job appends its result to a shared annotation. Keep the summary's `SHARD_COUNT` equal to `parallelism`: the summary is not itself a parallel job. Have the splitter print one relative spec path per line.

```yaml
steps:
  - label: ":rspec: Tests %n"
    command: ".buildkite/scripts/test-parallel.sh"
    parallelism: 4

  - wait: ~
    continue_on_failure: true

  - label: ":bar_chart: Summary"
    command: ".buildkite/scripts/test-summary.sh"
    env:
      SHARD_COUNT: "4"
```

**test-parallel.sh:**

```bash
#!/bin/bash
set -euo pipefail

JOB_INDEX="${BUILDKITE_PARALLEL_JOB}"
TOTAL="${BUILDKITE_PARALLEL_JOB_COUNT}"

# Clear a previous attempt's result before running the shard.
key="test-result-${JOB_INDEX}"
buildkite-agent meta-data set "$key" incomplete
paths=$(./scripts/split-tests.sh "$JOB_INDEX" "$TOTAL")
[[ -n "$paths" ]] || { echo "Empty shard" >&2; exit 1; }
mapfile -t specs <<< "$paths"
report="results-${BUILDKITE_JOB_ID}.json"
status=0
bundle exec rspec --format json --out "$report" --format progress -- "${specs[@]}" || status=$?

result=failed
if [[ -s "$report" ]]; then
  buildkite-agent artifact upload "$report"
  if (( status == 0 )) && jq -es 'length == 1 and .[0].summary.failure_count == 0' "$report" >/dev/null; then
    result=passed
  fi
fi
if [[ $result == failed && $status == 0 ]]; then status=1; fi

# Append this job's result to the shared annotation
buildkite-agent annotate --style "info" --context "test-progress" --append <<EOF
- Job ${JOB_INDEX}/$((TOTAL - 1)): ${result}
EOF
buildkite-agent meta-data set "$key" "$result"
exit "$status"
```

**test-summary.sh:**

```bash
#!/bin/bash
set -euo pipefail

TOTAL=${SHARD_COUNT:?}
[[ $TOTAL =~ ^[1-9][0-9]*$ ]] || exit 1
PASSED=0
FAILED=0
FAILURE_DETAILS=""

for ((i=0; i<TOTAL; i++)); do
  RESULT=$(buildkite-agent meta-data get "test-result-${i}" --default missing) || RESULT=unavailable
  if [[ "$RESULT" == "passed" ]]; then
    PASSED=$((PASSED + 1))
  else
    FAILED=$((FAILED + 1))
    case $RESULT in
      failed|incomplete|missing|unavailable) ;;
      *) RESULT=invalid ;;
    esac
    FAILURE_DETAILS+="- Job ${i}: ${RESULT}"$'\n'
  fi
done

if [[ "$FAILED" -eq 0 ]]; then
  buildkite-agent annotate --style "success" --context "test-summary" <<EOF
## :white_check_mark: All ${PASSED} test jobs passed
EOF
else
  buildkite-agent annotate --style "error" --context "test-summary" <<EOF
## :x: ${FAILED}/${TOTAL} test jobs failed or lacked a passing result
${FAILURE_DETAILS}
EOF
  exit 1
fi
```

---

## Cross-job state machine with meta-data and pipeline upload

A build where early steps determine what runs later by setting meta-data and dynamically uploading pipelines.

```yaml
steps:
  - label: ":mag: Analyze"
    command: ".buildkite/scripts/analyze.sh"

  - wait

  - label: ":pipeline: Plan"
    command: ".buildkite/scripts/plan.sh"
```

**analyze.sh:**

```bash
#!/bin/bash
set -euo pipefail

# Compare the latest commit with its first parent (requires both commits).
CHANGED=$(git diff --no-renames --name-only HEAD~1 HEAD)

# Classify changes and store as meta-data
if grep -q '^src/' <<< "$CHANGED"; then
  buildkite-agent meta-data set "needs-build" "true"
else
  buildkite-agent meta-data set "needs-build" "false"
fi

if grep -qE '^(test|spec)/' <<< "$CHANGED"; then
  buildkite-agent meta-data set "needs-test" "true"
else
  buildkite-agent meta-data set "needs-test" "false"
fi

if grep -qE '^(Dockerfile|docker-compose)' <<< "$CHANGED"; then
  buildkite-agent meta-data set "needs-docker" "true"
else
  buildkite-agent meta-data set "needs-docker" "false"
fi
```

**plan.sh:**

```bash
#!/bin/bash
set -euo pipefail

NEEDS_BUILD=$(buildkite-agent meta-data get "needs-build")
NEEDS_TEST=$(buildkite-agent meta-data get "needs-test")
NEEDS_DOCKER=$(buildkite-agent meta-data get "needs-docker")

# Build pipeline YAML based on analysis results
PIPELINE="steps:"

if [[ $NEEDS_BUILD == true || $NEEDS_TEST == true || $NEEDS_DOCKER == true ]]; then
  PIPELINE="${PIPELINE}
  - label: ':hammer: Build'
    key: 'build'
    command: 'make build'"
fi

if [[ "$NEEDS_TEST" == "true" ]]; then
  PIPELINE="${PIPELINE}
  - label: ':test_tube: Test'
    key: 'test'
    command: 'make test'
    depends_on: 'build'"
fi

if [[ "$NEEDS_DOCKER" == "true" ]]; then
  PIPELINE="${PIPELINE}
  - label: ':docker: Docker Build'
    key: 'docker'
    command: 'make docker-build'
    depends_on: 'build'"
fi

# If nothing changed that we care about, skip
if [[ "$PIPELINE" == "steps:" ]]; then
  PIPELINE="steps:
  - label: ':white_check_mark: Nothing to do'
    command: 'echo No relevant changes detected'"
fi

printf '%s\n' "$PIPELINE" | buildkite-agent pipeline upload --no-interpolation
```

---

## Block step to meta-data to trigger

Collect user input via a block step, read the values from meta-data, and trigger a downstream pipeline.

```yaml
steps:
  - block: ":rocket: Deploy"
    if: build.branch == "main" && build.pull_request.id == null
    prompt: "Choose deploy target"
    fields:
      - key: "deploy-env"
        text: "Environment"
        default: "staging"
        hint: "staging or production"
      - key: "deploy-version"
        text: "Version tag"
        required: true

  - label: ":pipeline: Trigger deploy"
    if: build.branch == "main" && build.pull_request.id == null
    command: ".buildkite/scripts/trigger-deploy.sh"
```

**trigger-deploy.sh:**

```bash
#!/bin/bash
set -euo pipefail

# Block step field values are stored as meta-data automatically
ENV=$(buildkite-agent meta-data get "deploy-env")
VERSION=$(buildkite-agent meta-data get "deploy-version")
[[ $ENV == staging || $ENV == production ]] || exit 1
[[ $VERSION =~ ^v?[0-9]+\.[0-9]+\.[0-9]+$ ]] || exit 1

buildkite-agent annotate "Deploying **${VERSION}** to **${ENV}**" \
  --style "info" --context "deploy-trigger"

# Encode values as data and prevent a second expansion of dollar signs.
pipeline=$(jq -n --arg target "$ENV" --arg version "$VERSION" --arg branch "$BUILDKITE_BRANCH" '
  "Deploy \($version) to \($target)" as $message |
  {steps: [{trigger: "deploy-service", label: $message, build: {
    branch: $branch, message: $message,
    meta_data: {"deploy-env": $target, "deploy-version": $version}
  }}]}')
buildkite-agent pipeline upload --no-interpolation <<< "$pipeline"
```

---

## OIDC-authenticated Docker push with secret redaction

Use a registry configured to accept Buildkite OIDC tokens as Docker passwords for the `buildkite` user. Keep Docker credentials outside the build context.

```bash
#!/bin/bash
set -euo pipefail

set +x
REGISTRY="registry.example.com"
IMAGE_TAG="${REGISTRY}/myapp:${BUILDKITE_BUILD_NUMBER}"
config=$(mktemp -d)
trap 'rm -rf -- "$config"' EXIT
export DOCKER_CONFIG="$config"
docker build -t "${IMAGE_TAG}" .

# Request OIDC token and authenticate with the registry
buildkite-agent oidc request-token \
  --audience "https://${REGISTRY}" \
  --lifetime 300 \
  | docker login "${REGISTRY}" -u buildkite --password-stdin

docker push "${IMAGE_TAG}"

# Store the image tag for downstream jobs
buildkite-agent meta-data set "image-tag" "${IMAGE_TAG}"

# Annotate with the published image
buildkite-agent annotate --style "success" --context "docker-push" <<EOF
:docker: Published \`${IMAGE_TAG}\`
EOF
```

---

## OIDC with AWS role assumption

Use the AWS CLI web identity provider in a job without other AWS credentials. Keep tokens out of process arguments and temporary AWS credentials out of shell variables.

```bash
#!/bin/bash
set -euo pipefail

set +x
private=$(mktemp -d)
trap 'rm -rf -- "$private"' EXIT
export AWS_WEB_IDENTITY_TOKEN_FILE="$private/token"
export AWS_ROLE_ARN="arn:aws:iam::123456789012:role/buildkite-deploy"
export AWS_ROLE_SESSION_NAME="buildkite-${BUILDKITE_BUILD_NUMBER}"
buildkite-agent oidc request-token --audience sts.amazonaws.com --lifetime 300 \
  > "$AWS_WEB_IDENTITY_TOKEN_FILE"
HOME="$private" aws s3 cp build/app.tar.gz s3://deploy-bucket/releases/
```

---

## Parallel job coordination with locks

Use only for a machine-local database and agents sharing the same `agent-api` lock service. For a database shared across hosts, use a single migration step before the test jobs.

```bash
#!/bin/bash
set -euo pipefail

key="db-migrate-${BUILDKITE_BUILD_ID}"
state=$(buildkite-agent lock do "$key" --lock-wait-timeout 5m)
case $state in
  do)
    bundle exec rails db:migrate
    buildkite-agent lock done "$key" ;;
  done) ;;
  *) exit 1 ;;
esac

echo "+++ Running tests"
.buildkite/scripts/test-parallel.sh
```

---

## Exclusive deploy with acquire/release locks

Only serialize deploys this way when all deploy jobs share one machine and the same `agent-api` lock service. An EXIT trap cannot run after SIGKILL.

> For cross-machine concurrency groups, see the **buildkite-pipelines** skill.

```bash
#!/bin/bash
set -euo pipefail

echo "+++ Acquiring deploy lock"
TOKEN=$(buildkite-agent lock acquire "deploy-production" --lock-wait-timeout 10m)
trap 'buildkite-agent lock release "deploy-production" "${TOKEN}"' EXIT

echo "+++ Deploying"
buildkite-agent step update "label" ":rocket: Deploying to production..."

./scripts/deploy.sh

buildkite-agent step update "label" ":white_check_mark: Deployed to production"
buildkite-agent annotate "Deployed at $(date -u +%Y-%m-%dT%H:%M:%SZ)" \
  --style "success" --context "deploy"
```

---

## Environment debugging in hooks

Check for expected names in the current shell. Never save environment snapshots, even in debug mode.

**environment hook** (`.buildkite/hooks/environment`):

```bash
#!/bin/bash

# Set up shared variables
export APP_ENV="test"
export DATABASE_URL="postgres://localhost:5432/test"

```

**pre-command hook** (`.buildkite/hooks/pre-command`):

```bash
#!/bin/bash

if [[ "${BUILDKITE_AGENT_DEBUG:-}" == "true" ]]; then
  set +x
  for key in APP_ENV DATABASE_URL; do
    if [[ -v $key ]]; then echo "$key set"; else echo "$key missing"; fi
  done
fi
```

---

## Dynamic annotation dashboard

Build a live-updating dashboard annotation that multiple steps contribute to throughout a build.

```bash
# Step 1: Initialize the dashboard
buildkite-agent annotate --style "info" --context "dashboard" <<'EOF'
## Build Dashboard
| Stage | Status | Duration |
|-------|--------|----------|
EOF

```

Save only the function in `.buildkite/scripts/dashboard-helpers.sh`. Make each contributor depend on the initialization step so it cannot overwrite earlier updates.

```bash
update_dashboard() {
  local stage="$1" status="$2" duration="$3"
  buildkite-agent annotate --style "info" --context "dashboard" --append <<EOF
| ${stage} | ${status} | ${duration} |
EOF
}
```

**Usage in each step:**

```bash
#!/bin/bash
set -euo pipefail
source .buildkite/scripts/dashboard-helpers.sh

START=$(date +%s)
make lint
DURATION=$(($(date +%s) - START))

update_dashboard "Lint" ":white_check_mark:" "${DURATION}s"
```

---

## Secrets from external vault with redaction

Fetch secrets from HashiCorp Vault and redact them from build logs.

```bash
#!/bin/bash
set -euo pipefail

set +x
# Authenticate to Vault using Buildkite OIDC
VAULT_TOKEN=$(buildkite-agent oidc request-token --audience "https://vault.internal" \
  | vault write -field=token auth/jwt/login role=buildkite jwt=-)

printf '%s' "${VAULT_TOKEN:?}" | buildkite-agent redactor add

# Fetch application secrets
DB_PASSWORD=$(VAULT_TOKEN="$VAULT_TOKEN" vault kv get -field=password secret/myapp/db)
API_KEY=$(VAULT_TOKEN="$VAULT_TOKEN" vault kv get -field=key secret/myapp/api)

# Redact both values
printf '%s' "${DB_PASSWORD:?}" | buildkite-agent redactor add
printf '%s' "${API_KEY:?}" | buildkite-agent redactor add
unset VAULT_TOKEN
DB_PASSWORD="$DB_PASSWORD" API_KEY="$API_KEY" ./scripts/deploy.sh
```

---

## Artifact chain across builds

Only deploy artifacts from trusted parent pipelines. Check the triggering pipeline and build against trusted Buildkite context before extracting files, not user-supplied meta-data.

**Parent pipeline step:**

```bash
#!/bin/bash
set -euo pipefail

# Build the artifact
make build
[[ -s dist/app.tar.gz ]] || exit 1
buildkite-agent artifact upload "dist/app.tar.gz"

# Trigger the child after the upload succeeds
buildkite-agent pipeline upload --no-interpolation <<'YAML'
steps:
  - trigger: "deploy-pipeline"
    label: ":rocket: Deploy"
    if: build.branch == "main" && build.pull_request.id == null
YAML
```

**Child pipeline step:**

```bash
#!/bin/bash
set -euo pipefail

[[ ${BUILDKITE_TRIGGERED_FROM_BUILD_PIPELINE_SLUG:-} == release-build ]] || exit 1
PARENT_BUILD=${BUILDKITE_TRIGGERED_FROM_BUILD_ID:?}

# Download artifact from parent build
buildkite-agent artifact download "dist/app.tar.gz" . --build "${PARENT_BUILD}"

# Deploy it
tar xzf dist/app.tar.gz
./scripts/deploy.sh
```
