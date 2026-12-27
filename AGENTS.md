# Working on Penelope

Penelope manages BigQuery and Cloud Storage backups. The Go API and scheduled workers share PostgreSQL state. The Vue frontend can run entirely against in-memory fixtures.

## Protect backup data

- **Use a disposable PostgreSQL database for integration tests.** [REST tests](pkg/http/rest/init_test.go) and [task tests](pkg/tasks/init_test.go) delete rows in `init()`, even when `-run` matches no tests. [Repository tests](pkg/repository/source_metadata_job_repository_test.go) also clear tables. A local address alone does not establish that the database is disposable.
- Use the mock frontend for UI work. Keep demo recovery commands commented out. Never run a restore, cleanup or real backup as a routine verification step.
- Keep service account keys, database passwords and `frontend/vite.local-http-headers.json` out of commits. Use the checked-in fake credentials only for tests.

## Find the right layer

- `main.go` and `cmd/app.go` wire providers and processors. Follow HTTP requests from [route registration](pkg/http/rest/api.go) through `pkg/http/actions` to `pkg/processor`. Keep authorization checks on the server.
- `pkg/repository` owns persistence. Add versioned Flyway migrations under `resources/migrations/` for schema changes. Leave applied migrations intact.
- [Task dispatch](pkg/tasks/tasks_multiplexer.go) connects `cron.yaml` to workers in `pkg/tasks`. Keep maintenance operations safe to retry after lease expiry. See the [lease and heartbeat rules](Readme.md#migration).

## API changes

Compare [OpenAPI](resources/openapi.yaml) with the Go handlers and [request types](pkg/requestobjects/backup_request.go) before regenerating the TypeScript client.

**Check the snapshot interval field.** The schema calls it `snapshot_frequency` on update. Go and the [checked-in client](frontend/src/models/api/models/UpdateRequest.ts) use `snapshot_frequency_in_hours`. Regenerating from the current schema drops the field used by the edit dialog.

When changing the contract, align the schema with the server, run `pnpm openapi:gen` from `frontend/` and inspect the diff in `src/models/api/`. Keep generated files free of manual edits. Update the mock API and [client tests](frontend/tests/mockApi.test.ts) alongside the contract.

## Frontend

Run these commands from `frontend/` with Node.js 26.15.1 LTS and the pnpm version pinned in `package.json`.

- Install with `pnpm install --frozen-lockfile`. Start `pnpm serve:mock` and open the URL Vite prints (default port 9051). Reload to reset the data. `pnpm serve` proxies `/api` to the Go server on port 8081.
- Try `?scenario=empty`, `?scenario=large` or `?scenario=error` for the affected workflow. See [mock scenarios](frontend/README.md#testing-penelope-with-mock-data). Fixtures live in `src/mocks/data.ts` and request handling in `src/mocks/api.ts`. Keep them isolated to mock mode.
- Keep backup rules and API calls in `src/`. Use [backupForm.ts](frontend/src/helpers/backupForm.ts) for draft and payload conversions. A one-time backup is sent as `Snapshot` with `frequency_in_hours: 0`. The response can omit that zero.
- Reuse [@company/ui](frontend/packages/ui/README.md) components and semantic tokens. Keep shared components independent of Penelope. Give controls accessible labels, use `hint` for essential instructions and reserve `help` for optional explanations. Check keyboard navigation and narrow screens for changed dialogs and tables.

### Frontend checks

| Scope         | Checks from `frontend/`                                                                                                                             |
| ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------- |
| One workflow  | `pnpm exec vitest run tests/create.test.ts` (substitute the affected test file)                                                                     |
| Whole app     | `pnpm test` and `pnpm build --outDir "$(mktemp -d)"` to type-check and build outside the tracked `dist/` directory                                  |
| Changed files | Pass their paths to `pnpm exec eslint` and `pnpm exec prettier --check`. Both `pnpm lint` and `pnpm fmt` rewrite files across the workspace.        |
| Shared UI     | Update `packages/ui/tests/` and `catalog/components/`. Run `pnpm ui:build` and `pnpm build-storybook`. Use `pnpm storybook` for interactive checks. |
| Offline demo  | Run `node demo/build.mjs` and open `demo/output/Penelope.html`.                                                                                     |

## Go checks

Run from the repository root with the Go version declared in [go.mod](go.mod). Format changed Go files with `gofmt`. Use `go build ./...` to check compilation without running test initializers.

For the full suite, follow the [Go workflow](.github/workflows/go.yml) with an isolated database.

1. Explicitly set `POSTGRES_HOST`, `POSTGRES_PORT`, `POSTGRES_DB`, `POSTGRES_USER` and `POSTGRES_PASSWORD` for the disposable instance. Unset `POSTGRES_SOCKET` because it overrides TCP settings in the service client.
2. Apply `resources/migrations/` to that same database with Flyway.
3. Set `GOOGLE_APPLICATION_CREDENTIALS` to `"$PWD/resources/credentials/fake-service-account.json"` and run `TZ=UTC go test -p 1 ./...`. Run packages serially because they share tables.

Report which checks ran and any unverified behavior. Keep the diff focused on the request and exclude local settings and build output.
