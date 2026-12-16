# Webhooks

Use the main skill to identify whether the operation concerns an outbound notification, inbound GitHub processing, repository webhook registration, or the organization GitHub App connection. Changing one does not configure the others.

The inbound processing toggle requires `read_pipelines` or `write_pipelines`, Full Access, an eligible pipeline, and expanded webhook triggers. Unavailable configurations return `404`.

## Reconcile an outbound webhook

Use `read_notification_services` and `write_notification_services` plus organization administrator access or the **Manage Notification Services** permission.

1. List notification services and match the webhook by stable destination and provider fields.
1. Fetch the matched service before mutation. Display only non-secret fields: the API returns webhook tokens in full, and destination URLs can contain credentials.
1. Compare only fields managed by the integration.
1. Create when absent; update, enable, or disable when present; delete only with explicit destructive intent.
1. Re-read the service and verify non-secret fields.

Do not infer that an omitted or redacted response field must be replaced. Secret response behavior varies by provider. Follow the [notification services REST reference](https://buildkite.com/docs/apis/rest-api/organizations/notification-services) for request fields and provider behavior.

Common generally available service types include webhook, legacy Slack incoming webhook, EventBridge, Datadog, and OpenTelemetry. OAuth Slack Workspace and Linear require browser creation and authorization; common fields can be managed through the API afterward.

## Handle outbound events

Authenticate before dispatch. For [Pipelines webhooks](https://buildkite.com/docs/apis/webhooks/pipelines#webhook-signature), require the configured mode over HTTPS. Reject missing or malformed authentication; never fall back from signature to token mode.

Keep handlers safe:

- Prefer `X-Buildkite-Signature`. Parse `timestamp` and `signature`, reject timestamps outside a short clock tolerance, and compare the hex HMAC-SHA256 in constant time. Use the webhook token as the key and the timestamp text, a literal `.`, and the unmodified request bytes as the message.
- In token mode, compare `X-Buildkite-Token` with the expected token in constant time.
- Parse the verified body and route by `event`, not the unsigned `X-Buildkite-Event` header. Validate the fields required for that event.
- Return success quickly and move slow work to a queue.
- Make processing idempotent because deliveries can repeat.
- Query REST or GraphQL by payload IDs when the event omits needed retry or relationship context.
- Record the event name and stable object IDs without logging tokens or secret values.

Do not auto-retry a build solely from a failure event. Verify retry history, command idempotency, and external side effects first.

## Diagnose inbound GitHub delivery

Check the layers independently:

1. Confirm the organization GitHub App or repository connection can access the repository.
1. Confirm the repository has a webhook registration or supported app-based delivery path.
1. Read the pipeline `github-webhooks` processing resource and distinguish `404` eligibility from an absent pipeline.
1. Check that expanded webhook triggers are configured before enrollment.
1. Inspect repository delivery and Buildkite processing results separately.

See the [pipelines REST reference](https://buildkite.com/docs/apis/rest-api/pipelines) for the current processing endpoints and [GitHub integration documentation](https://buildkite.com/docs/pipelines/source-control/github) for repository-side setup.
