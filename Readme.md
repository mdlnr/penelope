# Penelope - GCP Backup Solution

![image](frontend/public/Penelope_250.jpeg)

<!--TOC-->

- [Penelope - GCP Backup Solution](#penelope---gcp-backup-solution)
- [Introduction](#introduction)
- [Requirements](#requirements)
- [Getting Started](#getting-started)
  - [Migration](#migration)
  - [Running Go tests](#running-go-tests)
  - [Local Compose setup](#local-compose-setup)
  - [Configuration](#configuration)
- [Deploy Basic Setup](#deploy-basic-setup)
  - [1. Step: Migration with Flyway](#1-step-migration-with-flyway)
  - [2. Step: Configuration of App Engine](#2-step-configuration-of-app-engine)
  - [3. Step: Penelope Deployment](#3-step-penelope-deployment)
  - [4. Step: Configuration of Cron-Jobs](#4-step-configuration-of-cron-jobs)
  - [5. Step: Cron-Jobs Scheduling](#5-step-cron-jobs-scheduling)
- [Providers](#providers)
  - [The Secret Provider](#the-secret-provider)
  - [Backup Provider](#backup-provider)
  - [Target Principal Provider](#target-principal-provider)
  - [Principal Provider](#principal-provider)
    - [User Principal:](#user-principal)
    - [Role Binding:](#role-binding)
    - [PrincipalProvider Interface:](#principalprovider-interface)
    - [Importance of PrincipalProvider:](#importance-of-principalprovider)
  - [Source Project Provider](#source-project-provider)
- [Backup health](#backup-health)
- [Internal Data Model and Backup Mechanics](#internal-data-model-and-backup-mechanics)
- [Role and rights concept](#role-and-rights-concept)
  - [Service accounts](#service-accounts)
    - [Runner](#runner)
    - [Backup](#backup)
    - [Storage Transfer Service Account](#storage-transfer-service-account)
- [Backup settings](#backup-settings)
  - [Schedules and updates](#schedules-and-updates)
  - [Storage estimates](#storage-estimates)
  - [Backup Settings for Time To Life/Move (TTL/TTM)](#backup-settings-for-time-to-lifemove-ttlttm)
    - [Mirror TTL](#mirror-ttl)
    - [Snapshot TTL](#snapshot-ttl)
    - [Archive Transition (Archive TTM)](#archive-transition-archive-ttm)
  - [Cloud Storage](#cloud-storage)
    - [Trashcan for Cloud Storage](#trashcan-for-cloud-storage)
    - [Cloud Storage limitations](#cloud-storage-limitations)
  - [BigQuery](#bigquery)
    - [BigQuery limitations](#bigquery-limitations)
    - [Native BigQuery Table Snapshots](#native-bigquery-table-snapshots)

<!--TOC-->

# Introduction

Penelope is a tool, which allows you to back up data stored in GCP automatically. You can create backups from BigQuery
datasets and tables as well as from Cloud Storage buckets within Google Cloud Storage. For authentication against
GCP services Penelope uses Google service accounts for performing backups and it assumes that it is behind an
authentication provider like [Google Identity Aware Proxy](https://cloud.google.com/iap).

The optional [remote MCP endpoint](docs/mcp-server-plan.md) lets authorized operators monitor backups
and preview an isolated recovery. See the [team setup guide](docs/mcp-clients/README.md) for Codex,
GitHub Copilot and OpenCode.

Penelope consists of three main components:

* A Docker image for a server written in GO providing an API with different methods to create, start, etc. backups
* A web frontend allowing users to easily create and manage backup jobs
* A PostgreSQL database storing different pieces of information about backup jobs

**Bellow:** Screenshot from Penelope using the form to create a new backup

![Backup Form](resources/screenshots/backup_form_screentshot.png?raw=true)

# Requirements

To try the [frontend with mock data](frontend/README.md#testing-penelope-with-mock-data), run `cd frontend`, `pnpm install --frozen-lockfile` and `pnpm serve:mock` with Node.js 26.15.1 LTS and the pnpm version pinned in `frontend/package.json`. The following requirements apply to the backend.

* Go >= 1.27.5
* PostgreSQL 15 or newer with [general availability in Cloud SQL](https://docs.cloud.google.com/sql/docs/postgres/db-versions). Compose and CI use PostgreSQL 18.6.
* Google Service Account

If you have existing PostgreSQL 13 data from Compose, preserve the old volume and follow the [PostgreSQL major upgrade procedure](https://www.postgresql.org/support/versioning/) before switching to 18. Changing the image tag alone does not migrate the data.

Because Penelope uses the Google Cloud SDK, you first have to set up your local environment to access GCP. You need
to create a Google service account to authenticate Penelope.
See [Creating and managing service accounts](https://cloud.google.com/iam/docs/creating-managing-service-accounts)
documentation for more details.

# Getting Started

This repository provides a starter kit to set up Penelope on your own. Penelope uses providers for different purposes,
for example penelope needs a credential to connect with the configured database (see environment variables). You can
use Penelopes basic secret provider, which uses a specific environment variable to provide a secret credential, or
you can supply a provider that fetches credentials at runtime. Penelope needs five providers.

* `SecretProvider` - containing the method *GetSecret*, which provides the database password for given user.
* `SourceGCPProjectProvider` supplies the availability class and owner of a source project.
* `SinkGCPProjectProvider` - containing the method *GetSinkGCPProjectID*, which provides for a given GCP project id a
  specific cloud storage backup sink.
* `TargetPrincipalForProjectProvider` - contains the method *GetTargetPrincipalForProject*, which provides a target
  service account to be impersonated for a given project.
* `PrincipalProvider` - contains the method *GetPrincipalForEmail*, which provides the users principal (containing the
  user and role bindings) for a given email address.

## Migration

Penelope uses a PostgreSQL database to store the backup state. You can find the migrations under the
folder `resources/migrations/`.
You can use [Flyway](https://flywaydb.org/) to run the migrations against your own PostgreSQL database.

Before upgrading, run the migrations through `V1.1.1` and set `DEFAULT_GCP_SOURCE_PROJECT_PROVIDER_FILE_PATH`.
Use [source-projects.yaml](resources/provider/source-projects.yaml) as an example. Deploy the application
and [cron.yaml](cron.yaml) together. Drain older job dispatchers before starting the new ones so every
worker uses the database claims.

* `V1.1.0` lets native snapshot retention edits share one unfinished maintenance task. Edits made during
  a running task request another pass after that worker finishes.
* `V1.1.1` adds dispatch leases, retry generations and Storage Transfer operation names. Existing jobs
  and active maintenance leases are preserved. Transfers started before the upgrade fall back to the
  first matching operation started at or after the local job was created.

Migration `V1.0.9` adds `backup_maintenance_tasks`: an identity BIGINT key, a backup foreign key,
task name, JSONB parameters, and created/updated/finished audit timestamps. Updated timestamps are
maintained by a trigger. Only one unfinished task per `(backup_id, task_name)` is allowed, regardless
of parameters; completed rows remain as history and allow another task of the same name.

Workers must atomically claim an unfinished row whose lease is absent or expired, using
`SELECT ... FOR UPDATE SKIP LOCKED` and an `UPDATE ... RETURNING` in the same short transaction.
Each claim sets `locked_by`, a fresh application-generated UUID `lock_token`, `last_heartbeat_at`,
and `lease_expires_at`. Commit the claim before performing external work.
Heartbeat updates and completion must match the row ID and claim token and require an unexpired lease.
Renew the heartbeat and expiry together; on completion set `audit_finished_timestamp` and clear all
four lease fields. A zero-row update means ownership was lost and the worker must stop.

Expired leases allow another worker to retry after a crash. This is not an exactly-once execution
guarantee: a stalled worker may still be performing an external operation when its lease expires.
Maintenance operations must be idempotent or use fencing supported by the destination system.
`pkg/repository.NewBackupMaintenanceTaskRepository` exposes `Add`, `Claim`, `Heartbeat`, and `Finish`.
`Add` defaults omitted parameters to `{}` and returns `ErrMaintenanceTaskAlreadyPending` for an
unfinished duplicate without changing its parameters. `Claim` returns `(nil, nil)` when no task is
available and assigns a new claim token even when the same worker reclaims a task. `Heartbeat` returns
the renewed row; `Heartbeat` and `Finish` return `ErrMaintenanceTaskLeaseLost` for an expired, replaced,
or completed claim. Callers must inspect errors with `errors.Is`. Lease durations must be at least one
microsecond, and all lease decisions use the database clock. Workers must schedule heartbeats well
before expiry.

`pkg/tasks.newMaintenanceWorker` accepts the repository, a worker ID, lease duration, heartbeat interval,
and a map of task names to `MaintenanceTaskHandler` functions. `RunOnce` processes at most one task;
`Run` drains available tasks sequentially until the queue is empty or an error occurs. The heartbeat
interval must be less than half the lease duration and is also the timeout for repository calls.
While a handler runs, the worker renews its lease in the background. Renewal failure cancels the handler
context; handlers must honor cancellation and make external operations idempotent. Only successful
handlers with no cancellation or renewal error are finished. Failed or unknown tasks remain unfinished
and become claimable after lease expiry; the worker stops on the first error instead of retrying in a loop.
The `maintenance` task runs this worker with the `update_table_snapshot_expiration_date` handler.
Changing a native snapshot TTL queues this task in the same transaction as the backup edit.
The worker reads the current TTL and computes expiration from each table's creation time.
A partial failure leaves the task unfinished.

## Running Go tests

The repository, REST, MCP and task tests each create a fresh database on a local PostgreSQL test server,
apply the SQL migrations and drop that database when the package finishes. The test role needs
`CREATEDB` and access to the `postgres` maintenance database. The default connection is
`backupuser` with password `backupuserpassword` on `127.0.0.1:5432`.

To select another test server, set `PENELOPE_TEST_POSTGRES_HOST`, `PENELOPE_TEST_POSTGRES_PORT`,
`PENELOPE_TEST_POSTGRES_USER` and `PENELOPE_TEST_POSTGRES_PASSWORD` as needed. The test harness
ignores application connection settings, including `POSTGRES_SOCKET`, and generates its own database name.

```sh
GOOGLE_APPLICATION_CREDENTIALS="$PWD/resources/credentials/fake-service-account.json" go test ./...
```

## Local Compose setup

Build the web app from the repository root. Go serves the resulting `frontend/dist` directory on the same origin as `/api`.

```sh
(cd frontend && pnpm install --frozen-lockfile && pnpm build)
```

Set your project and impersonation account in [docker-compose.yaml](docker-compose.yaml).
Provide development credentials at `resources/credentials/gsa-key.json`. Check the three
[local provider files](resources/provider). The sample owner `test@example.com` can create backups
from `test-penelope` into `test-penelope-backup`. Substitute your test projects before creating real backups.
Local mode only changes where Penelope reads mappings. Backup operations still call Google Cloud.

For an isolated development machine, the following command opts into the test user and skips IAP.
Keep the port bound to loopback and leave both overrides unset for deployed services.

```sh
DEV_MODE=true SET_TEST_USER=test@example.com docker compose up
```

Open [the local app](http://localhost:8080). Select the source project and check its owner and
availability class. Compose initializes an empty PostgreSQL database from `resources/migrations`.
Upgrade existing databases separately using the migration instructions above.

## Configuration

Penelope uses environment variables for customization. Therefore, you can configure penelope to a certain degree
by setting specific environment variables (e.g. configure database connection). There are optional and required
settings. If you not provide required settings, penelope will not run.

| Name                                                  | Required | Description                                                                                                                         |
|-------------------------------------------------------|----------|-------------------------------------------------------------------------------------------------------------------------------------|
| `GCP_PROJECT_ID`                                      | required | Set the GCP project.                                                                                                                |
| `DEFAULT_PROVIDER_BUCKET`                             | required | Set the bucket for all providers                                                                                                    |
| `DEFAULT_BACKUP_SINK_PROVIDER_FOR_PROJECT_FILE_PATH`  | required | Set the path to the `.yaml` file which contains the target backup project for `SinkGCPProjectProvider`.                             |
| `DEFAULT_USER_PRINCIPAL_PROVIDER_FILE_PATH`           | required | Set the path to the `.yaml` file which contains the user principal for `PrincipalProvider`.                                         |
| `DEFAULT_GCP_SOURCE_PROJECT_PROVIDER_FILE_PATH`       | required | Set the path to the `.yaml` file with availability classes and owners for `SourceGCPProjectProvider`.                              |
| `DEFAULT_PROVIDER_CACHE_TTL`                          | required | Set  time to life (TTL) for data stored in cache by defualt providers                                                               |
| `DEFAULT_PROVIDER_IMPERSONATE_GOOGLE_SERVICE_ACCOUNT` | required | Set default impersonated google service account for `TargetPrincipalForProjectProvider`.                                            |
| `DEV_MODE` | optional | Skip IAP validation for local development only. Defaults to false. |
| `APP_JWT_AUDIENCE`                                    | required | Set the expected audience value of the jwt token.                                                                                   |
| `COMPANY_DOMAINS`                                     | required | Set the company domains for validating user email. Value can be a comma separated list.                                             |
| `DEFAULT_BUCKET_STORAGE_CLASS`                        | required | Set the default storage class for backup sinks.                                                                                     |
| `POSTGRES_SOCKET`                                     | required | Set socket address to PostgreSQL server.                                                                                            |
| `POSTGRES_HOST`                                       | required | Set host address to PostgreSQL server. If PostgreSQL socket is specified, setting this is optional.                                 |
| `POSTGRES_PORT`                                       | required | Set port of PostgreSQL server default to `5432`.                                                                                    |
| `POSTGRES_DB`                                         | required | Set name of PostgreSQL database.                                                                                                    |
| `POSTGRES_USER`                                       | required | Set username to connect with PostgreSQL database.                                                                                   |
| `POSTGRES_PASSWORD`                                   | required | Set password for user to connect with PostgreSQL database.                                                                          |
| `TOKEN_HEADER_KEY`                                    | required | Set the key for token header.                                                                                                       |
| `PENELOPE_MCP_ENABLED`                                | optional | Serve the read-only MCP tools on the existing app at `/mcp`. Defaults to `false`. |
| `PENELOPE_MCP_HOST`                                   | optional | Exact IAP-protected hostname, required when MCP is enabled. |
| `PENELOPE_MCP_PREVIEWS_ENABLED`                       | optional | Also expose recovery points and previews to authorized viewers and owners. Defaults to `false`. |
| `PENELOPE_HOST` | optional | Set to `127.0.0.1` when running Go directly for local development. Leave unset inside Compose and App Engine. |
| `PENELOPE_PORT` | optional | Override the platform `PORT`. The local default is 8080. |
| `STATIC_FILES_PATH` | optional | Vite build directory. Defaults to `frontend/dist`. |
| `PENELOPE_TRACING`                                    | optional | Set `true` to export traces to Google Cloud Trace via OpenTelemetry. Default is `false`.                                            |
| `PENELOPE_TRACING_METRICS_PREFIX`                     | optional | Deprecated – no longer used after migration to OpenTelemetry Cloud Trace exporter. Kept for backwards compatibility.                |
| `PENELOPE_USE_DEFAULT_HTTP_CLIENT`                    | optional | Switch to use default http request for testing by setting `true`. Default is `false`.                                               |
| `CORS_ALLOWED_METHODS`                                | optional | Set the allowed methods for CORS with a comma separated list. For example, `POST, PATCH, GET`                                       |
| `CORS_ALLOWED_ORIGIN`                                 | optional | Set the allowed origins for defined cors methods.                                                                                   |
| `CORS_ALLOWED_HEADERS`                                | optional | Set the allowed request headers.                                                                                                    |
| `TASKS_VALIDATION_HTTP_HEADER_NAME`                   | optional | Adds request validation to tasks triggers. Specifies the expected request head for validation.                                      |
| `TASKS_VALIDATION_HTTP_HEADER_VALUE`                  | optional | Expected value for request validation.                                                                                              |
| `TASKS_VALIDATION_ALLOWED_IP_ADDRESSES`               | optional | Adds ip address validation to tasks triggers. Multiple comma separated ip addresses can be specified.                               |
| `UNIFORM_BUCKET_LEVEL_ACCESS`                         | optional | Set uniform bucket level access for created backups (see [more](https://cloud.google.com/storage/docs/uniform-bucket-level-access)) |

# Deploy Basic Setup

This step-by-step guide will walk you through how to set up Penelope in your own Google App Engine instance. Let us
start with the database migration.

## 1. Step: Migration with Flyway

In the following you will learn, how you can use Flyway for migration. However, feel free to use any other tool which
fits best for your use case. The migration files are in the folder `resource/migrations` as already mentioned above.

```shell script
flyway migrate -url=jdbc:postgresql://<HOST>:<PORT>/<DB> -user=<USER> -password=<PW> -locations=filesystem:./resources/migrations
```

Because we are going to deploy Penelope to App Engine, it maybe useful to take
CloudSQL into consideration. You can use Cloud SQL Proxy to connect with your instance via a
secure connection. In order to find out more about the proxy client see the
[About the Cloud SQL Proxy](https://cloud.google.com/sql/docs/mysql/sql-proxy) documentation.

## 2. Step: Configuration of App Engine

Fill in the placeholders in [app.yaml](app.yaml). Keep the [Go runtime](https://docs.cloud.google.com/appengine/docs/standard/lifecycle/support-schedule)
aligned with `go.mod`. The [App Engine handler](https://docs.cloud.google.com/appengine/docs/standard/reference/app-yaml)
forwards HTTPS requests to Go, which serves the API, Vite assets and client-side routes including `/login`.

Build from the repository root before deploying. CI also publishes the bundle as `frontend-dist`.
If using the artifact, extract its contents into `frontend/dist`. The [upload rules](.gcloudignore)
include the bundle and exclude local credentials, provider mappings and dependencies.
Check the [upload list](https://docs.cloud.google.com/sdk/gcloud/reference/topic/gcloudignore)
with `gcloud meta list-files-for-upload` before deploying.

```sh
(cd frontend && pnpm install --frozen-lockfile && VITE_ENV=prod pnpm build)
PENELOPE_TEST_UI_DIR="$PWD/frontend/dist" GOOGLE_APPLICATION_CREDENTIALS="$PWD/resources/credentials/fake-service-account.json" go test -count=1 -run TestFrontendHistoryAndViteAssets ./pkg/http/rest
```

The smoke test uses the PostgreSQL test server described above. It loads the HTML and checks the
referenced JavaScript, CSS and icon through the application router.

## 3. Step: Penelope Deployment

Now that you have specified the configuration for Penelope, you are able to deploy the local application and
configuration settings with Cloud SDK. For more details on how to install or manage your GCP resources and
applications see [Google Cloud SDK Documentation](https://cloud.google.com/sdk/docs/quickstart). Since we are going to
deploy the application to app engine, we will use `gcloud app deploy` for deployment.

```shell script
gcloud app deploy app.yaml
```

## 4. Step: Configuration of Cron-Jobs

Before enabling cron, open `/` and `/login` on the deployed version. Verify that the JavaScript and CSS
requests return 200 with the expected content types and the authenticated API lists backups.

Deploy [cron.yaml](cron.yaml) to enable preparation, dispatch, polling and cleanup. The
`maintenance` task runs every ten minutes. The daily `reconcile` task retries incomplete destination
setup and applies saved retention settings.

```yaml
# cron.yaml
cron:
  - description: "prepare backup jobs"
    url: /api/tasks/prepare_backup_jobs
    schedule: every 60 minutes from 00:00 to 23:00
  - description: "schedule new jobs"
    url: /api/tasks/run_new_jobs
    schedule: every 10 minutes from 00:05 to 23:55
  # ...
``` 

## 5. Step: Cron-Jobs Scheduling

Deploying the `cron.yaml` configuration file to App Engine is straight forward. You just need to run the following
command and you are finished.

```shell script
gcloud app deploy cron.yaml
```

# Providers

This section is specifically tell you about the special Penelope providers. As mentioned before, there are four
providers which provide Penelope with information like where to store the backup, which role bindings has the user and
so on.
This repository contains default providers. However, you are able to implement your own providers. In the following,
you will find out how each default provider works and how you can implement your own provider. To use your own Penelope
defined providers use `AppStartArguments` and pass it to the run function of the `github.com/ottogroup/penelope/cmd`
package.

```go
package main

import (
	"github.com/ottogroup/penelope/cmd"
)

func main() {
	// Create all your providers here ...

	appStartArguments := cmd.AppStartArguments{
		SourceGCPProjectProvider:          sourceGCPProjectProvider,
		PrincipalProvider:                 principalProvider,
		SinkGCPProjectProvider:            sinkGCPProjectProvider,
		TargetPrincipalForProjectProvider: targetPrincipalForProjectProvider,
		SecretProvider:                    secretProvider,
	}

	cmd.Run(appStartArguments)
}
```

## The Secret Provider

Let's have a look at the first provider. The secret provider, specified by the `SecretProvider` interface, provides
Penelope with the database
password. This provider defines only one method. It receives a `context.Context` and `string` argument and returns
a `string` and `error` type. You can probably guess the meaning of each argument. However, we will go through
each parameter to be clear. The first expected argument is a context, which is created for each (http) request. This is
golang specific. If you want to find out more about the Context type, you can read
the [Package Context](https://golang.org/pkg/context/)
documentation. The next argument contains the database user name. All you have to do is to return the
password for this user. If you are not able to return the database password, you can return an error value.

```go
package secret

import "context"

type SecretProvider interface {
	GetSecret(ctxIn context.Context, user string) (string, error)
}
```

#### Default

The default provider is actually pretty straight forward. It basically doesn't care about the user argument. It just
returns the
value you have specified in the `POSTGRES_PASSWORD` environment variable. If this default provider is not advance enough
for your
need, then feel free to implement your own secret provider.

## Backup Provider

The tasks of the backup sink provider is to provide Penelope with a GCP project where the backup should be stored.
This provider is defined by the `SinkGCPProjectProvider` interface. The first argument is the same for all provider
methods,
which is again context. The next argument is the source GCP project id. It is the project of the source data, which
should
be backup on a target project. The task of this interface is to return the target project for the received source
project.

```go
package provider

import "context"

type SinkGCPProjectProvider interface {
	GetSinkGCPProjectID(ctxIn context.Context, sourceGCPProjectID string) (string, error)
}
```

#### Default

The default provide is a bit more complex this time. You will not only have to define the environment variables
`DEFAULT_PROVIDER_BUCKET` and `DEFAULT_BACKUP_SINK_PROVIDER_FOR_PROJECT_FILE_PATH`, you also have to store a `.yaml`
file
in the specified bucket. The content of the file should look like this.

```yaml
- project: project-one
  backup: project-one-backup
- project: project-two
  backup: project-two-backup
```

For each project you define a backup project (actually not that complex, huh?). But what happens, if a source
project is not listed in the file? Then the default implementation returns an error. You think there are other
solutions?
Maybe you would like to create a backup projects on-the-fly or just use the source project as the target project. Then
feel free to implement your own `SinkGCPProjectProvider`.

## Target Principal Provider

This provider can be more difficult to comprehend than the previous providers. Behind the scenes, Penelope uses
impersonation to create all the backup sinks and so on in GCP. And what does it impersonate to do all these tasks?
[Service accounts](https://cloud.google.com/iam/docs/understanding-service-accounts), which are special google account
to represent non-human user like applications. To determine which service account should be impersonated by Penelope,
the `TargetPrincipalForProjectProvider` interface is required. It returns the service account for a target project.

```go
package impersonate

import "context"

type TargetPrincipalForProjectProvider interface {
	GetTargetPrincipalForProject(ctxIn context.Context, projectID string) (string, error)
}
```

#### Default

The default is again pretty straight forward. You only have to define one single google service account, which should
be impersonated. This is done by setting the `DEFAULT_PROVIDER_IMPERSONATE_GOOGLE_SERVICE_ACCOUNT` environment variable.

## Principal Provider

This section explains the concept of a user principal and the role of the `PrincipalProvider` interface.

### User Principal:

* A `Principal` data type represents a user's identity and access rights within the system.
* It contains two components:
    * `email`: A string representing the user's email address (unique identifier).
    * `role_bindings`: A list of role bindings, which define a user's role within each project.

### Role Binding:

* A role binding associates a project ID with a user's role for that specific project.
* Possible roles are:
    * `None`: User has no access to the project.
    * `Viewer`: User can view project data but cannot modify it.
    * `Owner`: User has full access to the project, including editing and backup privileges.

### PrincipalProvider Interface:

* The `PrincipalProvider interface defines a single method:
    * `GetPrincipal(email: string) -> Principal`: This method takes a user's email address and returns their
      corresponding Principal data type.

### Importance of PrincipalProvider:

* The `PrincipalProvider` plays a crucial role in access control.
* By retrieving a user's principal data, the system can determine their roles for specific projects.
* This information is critical for authorizing actions:
    * Only `Owner` users can perform backups.
    * Users without the appropriate role (e.g., `None` or `Viewer`) cannot edit project data.

#### In summary:

* The Principal data type stores user identity and project access levels.
* The PrincipalProvider interface provides access to this information for authorization purposes.

```go
package provider

import (
	"context"
	"github.com/ottogroup/penelope/pkg/http/auth/model"
)

type PrincipalProvider interface {
	GetPrincipalForEmail(ctxIn context.Context, email string) (*model.Principal, error)
}
```

The data type `Principal` is shown in following source code, which contains additionally all relevant information.
You can see it consist of a `User` and a list of `ProjectRoleBinding`s. Furthermore, you can see that `User` only
consists of the email address. The `ProjectRoleBinding` contains the role for each project.

```go
package model

type Role string

type Principal struct {
	User         User
	RoleBindings []ProjectRoleBinding
}

type User struct {
	Email string
}

var (
	None   Role = "none"
	Viewer Role = "viewer"
	Owner  Role = "owner"
)

type ProjectRoleBinding struct {
	Role    Role
	Project string
}
```

#### Default

Set `DEFAULT_USER_PRINCIPAL_PROVIDER_FILE_PATH` to the user and role binding YAML path inside
`DEFAULT_PROVIDER_BUCKET`. With `IS_PROVIDER_LOCAL=true`, the bucket is a local directory.

```yaml
- user:
  email: 'first-user@example.de'
  role_bindings:
    - role: owner
      project: 'project-one'
    - role: viewer
      project: 'project-two'
- user:
  email: 'second-user@example.de'
  role_bindings:
    - role: viewer
      project: 'project-one'
    - role: viewer
      project: 'project-two'
```

## Source Project Provider

`SourceGCPProjectProvider` returns the availability class and data owner of a source project.

```go
package provider

import (
	"context"
)

type SourceGCPProjectProvider interface {
	GetSourceGCPProject(ctxIn context.Context, gcpProjectID string) (SourceGCPProject, error)
}
```

#### Default

Set `DEFAULT_GCP_SOURCE_PROJECT_PROVIDER_FILE_PATH` to the source-project YAML path inside
`DEFAULT_PROVIDER_BUCKET`. With `IS_PROVIDER_LOCAL=true`, the bucket is a local directory.

```yaml
- project: local-account
  availability_class: A1
  data_owner: john.doe
```

# Backup health

Open **Health** at `/health` to review all projects where you are a viewer or owner.
Select a project to narrow the report and select an indicator to inspect matching sources.
Expand a source for the backup ID, last schedule, latest failure and oldest stuck job.
**Jobs** opens read-only history. For BigQuery, the search starts with the selected table or partition.

The authenticated `GET /api/backups/health` endpoint shares the
[health query](pkg/repository/inspection_health.sql) with MCP and works with MCP disabled.
It reads PostgreSQL metadata and does not contact the backup destinations. Totals cover all
backups in scope, including paused and deleted definitions, before filtering and pagination.
A backup can have multiple source rows, including separate rows for table partitions.

* Failed jobs cover the last 24 hours. An older failure remains unresolved until a later
  job succeeds for the same source and backup.
* Queued or pending jobs are stuck after one hour without activity. Schedules include one
  hour of grace. Several overdue sources on one backup count as one overdue backup.
* Recovery point objective (RPO) risk uses the creation time of the latest successful
  snapshot job. Missing or expired evidence, mirrors and Cloud Storage give unknown
  coverage when the RPO applies. A recent job cannot confirm capture time, complete
  inventory or a successful restore.

# Internal Data Model and Backup Mechanics

Each definition in `backups` owns its jobs in `jobs`. A successful creation returns HTTP 201 and the
backup ID. If destination setup fails, the saved definition stays in `Provisioning` until reconciliation
finishes setup. Use the returned ID to check progress. Only `NotStarted` and `Prepared` backups can
launch jobs. A missing source leaves recovery available. After restoring the source, resume the backup
or request deletion.

PATCH only changes supplied fields. Use an empty list to clear a selection, zero days to disable
retention or archiving, and `snapshot_frequency_in_hours` to change a recurring snapshot schedule.
A status-only request leaves selections and retention unchanged. Deletion enters `ToDelete` and
waits for running jobs. Cleanup sets `BackupDeleted` after removing the destination data.

Each one-shot prepares once. It remains active while work is queued, running or awaiting a quota retry.
`Finished` means every job succeeded. `Incomplete` means some jobs succeeded and others failed.
`Failed` means there were no successful jobs.

Dispatchers claim work for 15 minutes. A retry uses the same BigQuery job ID unless a confirmed quota
failure requires a new attempt. For Cloud Storage, Penelope saves the exact transfer operation name.
A reused transfer job's older success cannot complete the new run.

```mermaid
flowchart LR
    Start[Poll transfer operation] --> A{Result available?}
    A --> |No| Pending
    A --> |Yes| B{Failed, aborted or failed objects?}
    B --> |Yes| FinishedError
    B --> |No| C{Done and successful?}
    C --> |Yes| FinishedOk
    C --> |No| Pending
```

BigQuery recovery selects the latest live successful export for each source at the requested time.
A mirror deletion ends that source's history until it is exported again. If recovery is partial,
the response includes a warning alongside the available commands.

# Role and rights concept

```mermaid
flowchart LR
    subgraph GCP_source_Project
    BigQuery
    GCS(Cloud Storage)
    end

    subgraph GCP_sink_Project
        SinkBucket
    end
    subgraph GCP_runtime_Project
        Backup(Backup)
        Runner--"impersonate"-->Backup
        Runner--"runs PenelopeApplication in"-->AppEngine
    end
    STS--"member of"-->GCP_sink_Project
    Backup--"PenelopeBackupManager"-->GCP_sink_Project
    Backup--"PenelopeDataExporter"-->GCP_source_Project
    STS(Storage Transfer Service SA)--"`storage.legacyBucketWriter 
    storage.legacyBucketReader`"-->SinkBucket
    STS--"storagetransfer.user"-->GCP_sink_Project
    STS--"storage.legacyBucketReader
    storage.objectViewer"-->GCP_source_Project
```

## Service accounts

### Runner

There should be one custom service account ```runner``` that is used to run the Penelope application. This service
account should have the following roles in the project it runs:

* CloudSQL Client (`roles/cloudsql.client`)
    * to be able to connect to the database running in the same project as Penelope application
* Cloud Trace Agent
    * to be able to connect to write traces to Google Monitoring

### Backup

The GCP Projects that are created for the pure purpose to store only backup data will be accessed by the ```backup```
service accounts.

#### permission for runner service account

The ```runner``` service account should to be able to impersonate the```backup``` service account with the role: Service
Account Token Creator (`roles/roles/iam.serviceAccountTokenCreator`)

#### permission in data source (PenelopeDataExporter)

The ```backup``` service account should have the following roles in the source project:

* to be able to evaluate data store costs during backup creation
    * Monitoring Viewer (`roles/monitoring.viewer`)
* to be able to access project metadata
    * `resourcemanager.projects.get`
    * `resourcemanager.projects.list`
* to be able to list and get GCS bucket metadata
    * `storage.buckets.get`
    * `storage.buckets.list`
* to be able to make GCS Mirroring
    * Private Logs Viewer  (`roles/logging.privateLogViewer`)
* to be able to for GCS Mirroring strategy to check logging.list quota usage
    * `serviceusage.services.list`
* to be able to list and get BigQuery datasets/table/views metadata
    * `bigquery.datasets.get`
    * `bigquery.tables.get`
    * `bigquery.tables.list`
* to be able to list and export from BigQuery
    * `bigquery.tables.createSnapshot`
    * `bigquery.tables.export`
    * `bigquery.tables.getData`
    * `bigquery.tables.replicateData`

#### permission in data sink (PenelopeBackupManager)

The ```backup``` service account should have the following roles in the target (backup only) project:

* to be able to manage GCS buckets and its objects
    * `storage.buckets.create`
    * `storage.buckets.delete`
    * `storage.buckets.enableObjectRetention`
    * `storage.buckets.get`
    * `storage.buckets.getIamPolicy`
    * `storage.buckets.list`
    * `storage.buckets.setIamPolicy`
    * `storage.buckets.update`
    * `storage.objects.create`
    * `storage.objects.delete`
    * `storage.objects.get`
    * `storage.objects.list`
    * `storage.objects.update`
* to be able to trigger export jobs in BigQuery from source project(s)
    * BigQuery Job User (`roles/bigquery.jobUser`)
* to be able to create and manage native BigQuery table snapshots
    * `bigquery.datasets.create`
    * `bigquery.tables.update`
    * `bigquery.tables.delete`
* to reconcile native snapshot expiration using SQL in the target project
    * BigQuery Job User (`roles/bigquery.jobUser`) on the target project
    * `bigquery.tables.get` and `bigquery.tables.list` on the snapshot dataset
* to be able to create&update Storage Transfer jobs
    * Storage Transfer User (`roles/storagetransfer.user`)
* to be able to clean up backups that transit to status `BackupDeleted`
    * `storagetransfer.jobs.delete`
    * `storagetransfer.jobs.get`
    * `storagetransfer.jobs.list`
    * `bigquery.jobs.delete`
    * `bigquery.jobs.get`
    * `bigquery.jobs.list`
* to be able to check compliance permissions
    * `iam.denypolicies.list`
    * `iam.denypolicies.get`

### Storage Transfer Service Account

For the backup that are made for the bucket in the source project the service account - created by the Storage Transfer
Service, is used. The service agent's email uses the format
```project-SINK_PROJECT_NUMBER@storage-transfer-service.iam.gserviceaccount.com```.

#### permission in data source

Google's managed service account need following permission in the source project:

* to be able to export GCS date from source
    * on project level permissions that are part of following GCP roles
        * Storage Object Viewer (```roles/storage.objectViewer```)
        * Storage Legacy Bucket Reader (```roles/storage.legacyBucketReader```)
        * **NOTE**: this role can be set only on the bucket level you need to define custom role

#### permission in data sink

Google's managed service account need following permission in the target (backup only) project:

* on project level a role wit the following IAM permissions:
    * Storage Transfer User (`roles/storagetransfer.user`)

* on sink bucket level:
    * Storage Legacy Bucket Reader (```roles/storage.legacyBucketReader```)
        * **NOTE**: it is done automatically set by the ```runner``` service account
    * Storage Legacy Bucket Writer (```roles/storage.legacyBucketWriter```)
        * **NOTE**: it is done automatically set by the ```runner``` service account

# Backup settings

Penelope supports Cloud Storage and BigQuery backups.

## Schedules and updates

Preparation records the UTC hour when the run started. A mirror prepared at 10:00:20 is due
again at 11:00:00. A recurring snapshot uses its configured interval in hours. A zero interval
means a one-shot snapshot. PostgreSQL connections use UTC for job age and retention comparisons.

Send `backup_id` and the fields to change in `PATCH /api/backups`. Use `snapshot_frequency_in_hours`
for the interval. The legacy alias `snapshot_frequency` is accepted, and conflicting values
return HTTP 400. The [update response](resources/openapi.yaml) contains the ID, status and
available audit timestamps. Read the backup by ID for its complete configuration.

## Storage estimates

The estimate covers twelve 30-day periods at the current source size. For example, a single
1 GiB snapshot retained for 45 days incurs 30 days of storage in month one and 15 in month two.
Recurring snapshots add a full copy at each interval. Mirrors assume a stable source with a
single copy replaced when it expires. BigQuery estimates follow the selected tables and
exclusions. Cloud Storage estimates use the whole source bucket, even with path filters.

The estimate uses the [Cloud Billing catalog](https://docs.cloud.google.com/billing/docs/reference/rest/v1/services.skus/list)
in EUR. It includes replication for multi-region and dual-region writes, and prorates storage
and early deletion using [class minimums](https://docs.cloud.google.com/storage/docs/storage-classes)
and [lifecycle transitions](https://docs.cloud.google.com/storage/docs/lifecycle). It excludes
network transfers, operations, soft delete, changes in source size, discounts and taxes.

Penelope retains both selected regions and translates them into the
[bucket placement](https://docs.cloud.google.com/storage/docs/locations) at creation. The
`REGIONAL` option uses standard storage for multi-region and dual-region buckets. Some pairs
have [dedicated rates](https://cloud.google.com/storage/pricing). A native BigQuery snapshot
or a pair with no matching SKU mapping returns an empty `costs` array with an `unavailable_reason`.

## Backup Settings for Time To Life/Move (TTL/TTM)

There are three settings that affect stored backup data:

### Mirror TTL

With TTL set to zero, BigQuery keeps the latest successful export of each live table or partition.
Older revisions can be removed after four weeks if a successful successor exists. A confirmed
deletion starts a four-week recovery period. A positive mirror TTL also applies to the latest copy.

* Deletes objects in the backup bucket that are older than the configured TTL.
* added to meet regulatory requirements for data retention limitations in some industries

**IMPORTANT**:
This setting can eventually **delete** the entire backup after the configured TTL.
It is not recommended when the source data does not change frequently or is not continuously updated.

### Snapshot TTL

* Deletes objects in the backup bucket and tables/partition metadata that are older than the configured TTL.
* Added to meet regulatory requirements for data retention limitations in some industries and for oneshot backups.

**IMPORTANT**:
For Oneshot strategy, this setting will eventually **delete** the entire backup after the configured TTL.
It is not recommended to set this value for oneshot backups.

### Archive Transition (Archive TTM)

* Changes the storage class of objects in the backup bucket to Archive after the configured TTM.
* Added to reduce storage costs for long-term backups.

## Cloud Storage

Source of the backup is a Cloud Storage Bucket. Backups are performed using GCP's Storage Transfer Service. Data are stored in a GCS bucket.

| Feature                 | Oneshot                                 | Snapshot                                 | Mirroring                                |
|-------------------------|-----------------------------------------|------------------------------------------|------------------------------------------|
| Backup Frequency        | once                                    | every X hours, min=1                     | every hour                               |
| Retention Period        | configurable, default=0 (forever)       | configurable, default=0 (forever)        | configurable, default=0 (forever)        |
| Updated files in source | N/A                                     | Files are replaced                       | Files are replaced                       |
| Deleted files in source | N/A                                     | Files are kept in backup Bucket          | Files are kept in backup Bucket          |
| Trashcan support        | no                                      | no                                       | yes                                      |
| Object versioning       | N/A, default to GCP organization policy | N/A, default to GCP organization policy  | N/A, default to GCP organization policy  |

### Trashcan for Cloud Storage

Cloud Storage mirrors move deleted source objects into a separate prefix in the destination
bucket. The normal recovery period is four weeks. A later deletion at the same path can
replace the previous trashcan copy.

**Emptying the trashcan removes those recovery copies early.** Only source project owners can
schedule this operation. A second request while cleanup is scheduled or in progress returns
HTTP 409. The hourly worker claims the request, excludes concurrent trashcan moves and clears
tracking records after a successful sweep. A failed cleanup can be scheduled again. The worker
marks abandoned runs as failed on the next scan after one hour.

### Cloud Storage limitations

Penelope is deployed in Google App Engine Standard Environment. After years of testing we found out that the following limitations exists:

* up to 100 backups can be handled concurrently every 5 minutes
* up to 15,000 objects deleted objets in source can be moved to trashcan per minute

## BigQuery

Source of the backup is a BigQuery **Dataset** or specific **Table** or specific **Table partition
**. Backups are performed using BigQuery's Extract Jobs. Data are stored in a GCS bucket in AVRO format.

| Feature                           | Oneshot                                 | Snapshot                                                   | Mirroring                                                    |
|-----------------------------------|-----------------------------------------|------------------------------------------------------------|--------------------------------------------------------------|
| Backup Frequency                  | once                                    | every X hours, min=1                                       | every hour                                                   |
| Retention Period                  | configurable, default=0 (forever)       | configurable, default=0 (forever)                          | configurable, default=0 (forever)                            |
| Updated table/partition in source | N/A                                     | Full copy of table/partition is always made to a new path. | Only changed table/partition will be copied to backup bucket |
| Deleted table/partition           | N/A                                     | Existing copy are kept.                                    | Existing copy is kept for four weeks.                        |
| Trashcan support                  | no                                      | no                                                         | no                                                           |
| Object versioning                 | N/A, default to GCP organization policy | N/A, default to GCP organization policy                    | N/A, default to GCP organization policy                      |                    

### BigQuery limitations

Penelope is deployed in Google App Engine Standard Environment. After years of testing we found out that the following limitations exists:

* up to 1800 new BigQuery export jobs (for each Table/Partition) can be started every 5 minutes
* up to 100,000 new BigQuery export jobs can be handled per project per day - this is hard quota from Google Cloud Platform
* up to 15,000 objects deleted objets in source can be deleted from trashcan per minute

### Native BigQuery Table Snapshots

By default, BigQuery backups export table data to a GCS bucket in AVRO format, as described above. As an opt-in
alternative, a BigQuery backup can be configured to use GCP's native
[Table Snapshots](https://cloud.google.com/bigquery/docs/table-snapshots-intro) feature instead, by setting
`bigquery_options.use_native_table_snapshots=true` on the backup. This creates a point-in-time copy of each source
table directly in BigQuery - no data is exported to Cloud Storage, and **no GCS sink bucket is created** for the
backup.

* Only supported for `Strategy=Snapshot` backups (including Oneshot); rejected at creation time for `Strategy=Mirror`.
* The snapshot dataset is named `bkp_<sourceDataset>_<backupID>` in the target project and uses the source dataset's location.
  Compliance cannot guarantee 200 km of separation for native snapshots. Review write access
  on the BigQuery dataset separately because the bucket policy check only covers Cloud Storage.
* Each table is named `snapshot_<jobID>_<table>`. Hyphens in both IDs become underscores. For example, backup
  `backup-1` and job `job-1` for `sales.orders` use `bkp_sales_backup_1.snapshot_job_1_orders`.
* The configured **Snapshot TTL** (`SnapshotOptions.LifetimeInDays`) is applied as the snapshot table's native
  expiration when the REST API snapshot copy job is submitted (`DestinationExpirationTime` = submission time
  + Snapshot TTL). A TTL of `0` omits this field; reconciliation clears any inherited expiration.
  Retention is also enforced as the native
  BigQuery expiration time by reconciliation and maintenance using the REST Tables API, instead of a GCS bucket lifecycle rule.
  The handler discovers all standard tables, snapshots, and clones in the backup dataset and sets expiration to
  **each table's creation time + Snapshot TTL**; views and external tables are excluded.
  Existing partition expiration is cleared for regular tables and clones while preserving their partitioning
  configuration. Snapshot partitioning is immutable and is not modified; only snapshot table expiration is patched.
  Reconciliation does not extend retention. Changing the TTL queues maintenance for existing tables.
  A TTL of `0` removes table expiration. Setting an expiration in the past can immediately delete the snapshot.
* Deleting the backup queues removal of its snapshot tables. Native snapshots have no trashcan.
  A failed deletion keeps the backup in `ToDelete` for another cleanup attempt.
* Because there is no GCS sink bucket, Storage class/region/secondary region/Archive Transition settings do not
  apply and are ignored for backups using this option.
