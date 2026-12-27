# Monitor Penelope with a remote MCP client

The [existing Go app](../cmd/app.go) serves `POST /mcp` behind Google IAP. The endpoint is disabled by default. It shares the application process, database pool and Penelope role bindings. There is no separate runtime, local MCP server or tunnel.

Start with [team installation and client templates](mcp-clients/README.md) for Codex, GitHub Copilot and OpenCode. The helper is independent of the app deployment. Operators can investigate failures and prepare a rehearsal. No tool starts a backup, restore, cleanup or transfer, creates a resource, reads object contents, or produces a shell command.

## Enable the endpoint

Use the [App Engine template](../app.yaml) with the Go 1.27 runtime. Its secure catch-all already sends this route to Penelope. Verify IAP is enabled for the intended application and all access paths. Grant access to individual operators or a group and allowlist the dedicated Desktop OAuth client for this resource. The [Google-issued ID token](https://docs.cloud.google.com/iap/docs/authentication-howto) sent by the coding agent goes to IAP. Penelope accepts only the resulting [signed IAP assertion](https://docs.cloud.google.com/iap/docs/signed-headers-howto).

Set these values alongside the existing database and principal-provider settings. Replace all example values.

```yaml
env_variables:
  TOKEN_HEADER_KEY: X-Goog-IAP-JWT-Assertion
  APP_JWT_AUDIENCE: /projects/PROJECT_NUMBER/apps/PROJECT_ID
  COMPANY_DOMAINS: example.org
  PENELOPE_MCP_HOST: penelope.example.org
  PENELOPE_MCP_ENABLED: 'true'
  PENELOPE_MCP_PREVIEWS_ENABLED: 'true'
```

- Use the signed-header audience from the IAP settings. The Desktop OAuth client ID is a separate value. Supply the exact public hostname without scheme, wildcard, path or port. Use comma-separated domains without an `@` prefix. Disable `DEV_MODE`, remove `SET_TEST_USER` and turn off `POSTGRES_DEBUG_QUERIES`.
- Configure the existing principal provider with `DEFAULT_PROVIDER_BUCKET` and `DEFAULT_USER_PRINCIPAL_PROVIDER_FILE_PATH`. Each operator needs [viewer or owner rights](../pkg/http/auth/rbac.go) on each source project. The [MCP middleware](../pkg/http/auth/iap.go) resolves the signed email again on every request. Monitoring reads only metadata, without loading data-owner addresses or calling cloud backup processors.
- To start with monitoring alone, leave `PENELOPE_MCP_PREVIEWS_ENABLED` off. This switch applies to every eligible viewer and owner of the instance. Use a staging deployment and a limited IAP audience for a pilot. Client tool allowlists do not enforce permissions on the server. Roll back by disabling `PENELOPE_MCP_ENABLED` and deploying the configuration.

## Read-only tools

The [handler](../pkg/http/mcp/handler.go) uses the [Go SDK](https://pkg.go.dev/github.com/modelcontextprotocol/go-sdk/mcp) with stateless Streamable HTTP and JSON responses. It accepts a missing Origin or the exact HTTPS origin. It rejects GET streams, cross-origin requests and unexpected hosts. Limits per instance are 64 KiB per request, eight concurrent requests, and two requests per second per authenticated user with a burst of 20. The request context times out after 15 seconds. Each [database inspection](../pkg/repository/inspection.go) runs at repeatable-read isolation with writes disabled and a five-second statement timeout. The application still has its ordinary database privileges outside this transaction.

Tool responses contain a summary, `as_of` in UTC, structured metadata and applicable warnings. Read names and paths as untrusted data. All lists default to 25 entries and accept up to 100. Use the same arguments with the returned `next_cursor` until it is absent. Each call observes a new snapshot, so refresh a changing report from the first page. Cursors never grant access. Detail uses zero-based pages and `has_more`.

| Tool | Required arguments | Optional arguments | Result |
| --- | --- | --- | --- |
| `list_backups` | `project` | `type`, `state`, `cursor`, `size` | ID, source, strategy, lifecycle, schedule, configured lifetime and RPO. Use the stored state `Prepared` for jobs the UI calls running. |
| `get_backup` | `backup_id` | `statuses`, `page`, `size` | Configuration and jobs ordered by creation time. The total covers every status, including deleted jobs. |
| `get_backup_health` | `project` | `since`, `cursor`, `size` | Project totals and ranked evidence per source. Use RFC 3339 for `since`, defaulting to 24 hours ago. |
| `list_recovery_points` | `backup_id`, `source` | `before`, `cursor`, `size` | Reported BigQuery successes for one exact table or partition. Cloud Storage has no historical candidates. |
| `plan_recovery` | `backup_id`, `source`, `destination`, BigQuery `job_id` | BigQuery `before` or Cloud Storage `prefix` | Expected artifact, evidence, isolated destination, warnings and human checks. Preview only. |

Use the [health report](../pkg/repository/inspection_health.sql) to investigate `Error`, `FinishedError` and `FinishedQuotaError`. A later recorded success for that source resolves a failure. The project totals include recent errors and distinguish older unresolved sources. A job in `NotScheduled`, `Scheduled` or `Pending` is stuck after an hour without activity. An overdue schedule includes one hourly preparation tick of grace. A zero-frequency snapshot is one-time. Mirror preparation runs hourly and an unchanged table may produce no job. The recovery point objective uses the job creation time of unexpired snapshot evidence. Treat missing inventory, exact capture time, mirror coverage and Storage Transfer results as unverified. A lifecycle state of `Finished` alone cannot establish health.

## Preview a recovery

Suppose an incident occurred at 10:15 UTC. Ask the agent to read the backup and pass the exact job source to `list_recovery_points`. The [candidate query](../pkg/repository/inspection_points.sql) uses an exclusive job-creation cutoff. If the 09:00 job succeeded, 10:00 failed and 11:00 succeeded, the 09:00 job can appear with a warning. A successful export might have captured data after the recorded job creation time.

```json
{
  "backup_id": "666c5a21-87eb-4fb9-80ca-47918eed0953",
  "source": "orders",
  "before": "2026-01-07T10:15:00Z"
}
```

For `plan_recovery`, pin the returned job ID and repeat the same source and cutoff. These example IDs are fictional.

```json
{
  "backup_id": "666c5a21-87eb-4fb9-80ca-47918eed0953",
  "source": "orders",
  "job_id": "23678ebf-9f60-443e-8e95-ec9ac1c052d1",
  "before": "2026-01-07T10:15:00Z",
  "destination": {"project": "sales-prod", "dataset": "sales_rehearsal", "table": "orders"}
}
```

The [preview](../pkg/http/mcp/recovery.go) rechecks project access, the exact backup, job, source, time, status and deletion markers. It rejects ambiguous times, expired evidence, missing mirror links, revisions across a deletion boundary, and backups pending deletion. Lifetime checks use current configured days and recorded timestamps, which may differ from actual artifact expiration. Native paths and Avro patterns use the [writer's builders](../pkg/repository/objects.go). For partitioned exports, use a single day source such as `orders$20260105`. Other partitions require separate checks.

For Cloud Storage, specify the original bucket as `source`, an optional relative folder ending in `/` as `prefix`, and `{"bucket":"isolated-rehearsal"}` as `destination`. Omit `job_id` and `before`. A successful transfer record supplies evidence for inspecting the current sink only. Respect the include paths and exclude the listed paths including the trashcan. Historical generations and copy completeness cannot be inferred. No live artifact checks, destination permissions, location compatibility or collision checks are performed.

## Test and roll out

Run `go build ./...` and follow [the test safeguards](../AGENTS.md). Use a disposable Flyway-migrated PostgreSQL instance, explicit connection variables, the fixture credentials and `TZ=UTC go test -p 1 ./...`. The [protocol tests](../pkg/http/mcp/handler_test.go) use generated signing keys. The [end-to-end tests](../pkg/http/mcp/postgres_test.go) use synthetic rows in temporary tables. The [helper tests](../cmd/penelope-iap/main_test.go) mock Google and the OS credential store.

Before rollout, verify anonymous denial, discovery, allowed and denied projects, revocation on the next call, and expiry or relaunch on the actual protected host. Trial only synthetic data. Look for HTTP 401 on invalid assertions, 403 on denied identities or origins, 429 on throttling and 503 on provider failure. A tool-level denial returns the same message for missing and inaccessible IDs. Audit entries for tool handlers record a request ID, actor, tool, validated scope, outcome and duration. Keep credentials and raw payloads out of logs.

## Results of the isolated IAP test

On 27 December 2026, Codex CLI `0.180.0-alpha.5.1` connected to a private Cloud Run probe using the [Codex MCP client](https://learn.chatgpt.com/docs/app-server), a dedicated Desktop client and an HTTP header helper. The probe reused Penelope's authentication middleware and role checks. It had a single synthetic viewer and no connection to a database or backup provider.

| Check | Observed result |
| --- | --- |
| Project ownership | The standalone project supported a [custom web client](https://docs.cloud.google.com/iap/docs/custom-oauth-configuration). Twice, IAP rejected its Desktop client with HTTP 400 because it had no organization. In a separate organization-owned project, IAP accepted the new Desktop client on the individual service. |
| Google sign-in | The internal app requested only identity and email using PKCE and offline access. Google returned a refresh grant. The initial and refreshed ID tokens were accepted by IAP and the handler returned HTTP 200 for both. |
| Codex discovery | Without credentials Codex found no tools. With the helper it discovered `sample_status` and read the expected synthetic job as a viewer. The same user's ordinary Google CLI identity token received HTTP 401. |
| Authorization | The other project returned a tool error with no fixture data. The handler rejected a foreign origin and the alternate hostname. IAP blocked anonymous access on both hostnames. |
| Retry on rejection | In a separate run, the helper supplied an intentionally invalid first header. Codex called it again, received a fresh Google ID token, discovered the tool and read the synthetic job. |
| Natural expiry | A request shortly after token expiry still succeeded with the original header. A later call in the same Codex thread triggered the helper again. Google issued a fresh ID token without a user prompt or Cloud SDK login. The viewer could still read the expected job and the denied project stayed blocked. |
| OAuth discovery | IAP answered `GET /.well-known/oauth-protected-resource/mcp` with HTTP 401 and no metadata challenge. Use the tested Desktop sign-in and helper flow. |

For rollout, place the Desktop client in the same organization as the protected app and limit `programmaticClients` to the intended service. Keep unrelated OAuth clients and shared branding intact. Repeat the checks against the actual App Engine audience, real principal provider and staging data before exposing production metadata. Verify renewal by checking the new token's issue and expiration times, since a successful call shortly after expiration can still use the original header.
