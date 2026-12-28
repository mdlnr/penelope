# Penelope frontend

Penelope consumes [@company/ui](packages/ui/README.md) through a pnpm workspace. The library owns shared components and semantic tokens. API requests, permissions, backup rules and chart configuration belong to Penelope.

## Development

Use Node.js 26.15.1 LTS and the pnpm version pinned in package.json. Run commands from the frontend directory.

The build uses TypeScript 7 (`tsc`) for the Vite configurations. Vue's type checker and ESLint still need the TypeScript 6 compiler API, so the workspace uses [Microsoft's side-by-side installation](https://devblogs.microsoft.com/typescript/announcing-typescript-7-0/) for those tools.

| Command                          | Purpose                                                             |
| -------------------------------- | ------------------------------------------------------------------- |
| `pnpm install --frozen-lockfile` | Install the app and workspace dependencies                          |
| `pnpm storybook`                 | Open Storybook at http://localhost:6006                             |
| `pnpm serve`                     | Run Penelope on port 9051 with the API proxy targeting port 8081    |
| `pnpm serve:mock`                | Run Penelope with hot reload and in-memory sample data              |
| `pnpm demo`                      | Build and preview a standalone HTML file with the same sample data  |
| `pnpm test`                      | Run the component and workflow tests                                |
| `pnpm openapi:gen`               | Regenerate the API client after editing `../resources/openapi.yaml` |
| `pnpm ui:build`                  | Build the library and generate type declarations                    |
| `pnpm build-storybook`           | Type-check and build static Storybook into `catalog/dist`           |
| `pnpm build`                     | Type-check and bundle Penelope into `dist` for the Go server        |

## Languages

Choose **English** or **Deutsch** in the header. English is the default. Penelope saves the choice in `localStorage` under `penelope.locale` when storage is available. The selected language applies to the document, dialogs, notifications, search, dates, currency formatting and [shared UI controls](packages/ui/README.md#localization). Timestamps stay in the browser’s local time zone and prices keep the API currency.

Penelope owns the [English](src/i18n/en.json) and [German](src/i18n/de.json) Vue I18n catalogs. Use `t("backup.create")` from `@/i18n` in templates or computed values. Pass a number for plural forms, as in `t("common.days", days)`, or named values for interpolation. Keep both catalogs in sync and run `pnpm exec vitest run tests/i18n.test.ts`.

Use stable identifiers in filters, comparisons, request payloads and commands. Translate labels at display time. User data and server-provided descriptions, errors and compliance messages retain their original wording. Native input validation follows the browser language.

## Storybook

Storybook runs without the Penelope API. The existing `pnpm catalog` and `pnpm catalog:build` commands remain aliases.

- **Foundations** shows the brand palette, typography, charts and copyable design tokens.
- **Components** includes generated docs and interactive examples. Change props in Controls, switch themes and languages in the toolbar and review the Accessibility panel. **Pseudo (expanded)** lengthens shared UI text and marks it with brackets to reveal clipping. The stories supply their own example data and labels.
- **Patterns → Projects** lets you search, sort and create projects in memory. Reload to reset the sample data.

Add component stories under `catalog/components` using `UiButton.stories.ts` as a starting point. Keep app-specific API calls out of stories.

## Testing Penelope with mock data

Run `pnpm install --frozen-lockfile` once, then `pnpm serve:mock`. Open the URL printed by Vite. Look for **Mock data** or **Testdaten** in the header. The app signs in as `demo@example.com` without Go, PostgreSQL, GCP credentials or local proxy headers.

| Start at                                                                  | What to try                                                                                                                         |
| ------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------- |
| [Sample backups](http://127.0.0.1:9051/)                                  | Pause a backup, edit it and click **Refresh**. Open **orders** to page through jobs and try recovery.                               |
| [60 backups and a 240-job history](http://127.0.0.1:9051/?scenario=large) | Try sorting, pagination, and page selection. Search for `historical` to see long names, or `imports/staging` to see excluded paths. |
| [Empty list](http://127.0.0.1:9051/?scenario=empty)                       | Create a Cloud Storage or BigQuery backup. Try **Evaluate** before saving.                                                          |
| [Failed first request](http://127.0.0.1:9051/?scenario=error)             | Click **Try again** to load the sample backups.                                                                                     |
| [Health report error](http://127.0.0.1:9051/?scenario=health-error)       | Open **Health** and select **Try again** to load the report.                                                                        |
| [Cost estimate error](http://127.0.0.1:9051/?scenario=cost-error)         | Open **orders → Costs & checks**. Use **Retry estimate** while the checks remain visible.                                           |
| [Compliance error](http://127.0.0.1:9051/?scenario=checks-error)          | Open **orders → Costs & checks**. Use **Retry checks** while the storage estimate stays visible.                                    |

Each tab has its own data. **Refresh** keeps changes. Reloading the page resets the scenario. Costs, compliance and recovery results are illustrative. No backup or recovery jobs run. The scenario parameter only works in mock mode.

In **Health**, select **Sources with unresolved failures** and expand **warehouse** to find the older failure and the stuck job. **Jobs** opens the backup history with the BigQuery source search filled in. Switch to **demo-commerce** to see an empty filter result. Clear the indicator to see all sources in that project. In the large scenario, try paging before selecting an indicator. The counts cover all pages.

In **Costs & checks**, **orders** shows 12 monthly estimates for 30-day retention and a simulated write-access issue. Click the pass count to jump to the checks and select **Issues only**. **media-archive** has a stable monthly cost. The summary totals all 12 months. Switch between **Table** and **Chart** to compare the values. **inventory** uses native BigQuery snapshots, so only checks are requested. Results stay available when you switch tabs within the dialog. **Refresh** requests fresh results.

To try job history, open **View details** for **orders** and choose **Jobs**. Select **All failures**, then search for `completed_orders`. Clear the filters and expand a successful row to see both job IDs and the exact timestamps. **Get recovery commands** uses the job's creation time. Return to **Jobs** to resume where you left off.

In the large scenario, search **Jobs** for `demo-1-job-224` and choose **Search older jobs** twice. A search checks up to 100 jobs at a time, newest first. The counter shows how many have been checked while older jobs remain. You can search by source, Penelope or Google Cloud job ID, status, or date.

In **orders → Recovery**, choose **Preview latest** or filter successful jobs by local date, table or job ID. Preview `demo-1-job-4` in the default sample to see how one recovery time can include multiple tables. Expand the preview, switch the command platform and try copying or downloading the text. **Back to recovery points** keeps your filters. Try **inventory** for native snapshots and **metrics** for an empty history.

In **media-archive → Recovery**, enter `gs://demo-restore-test/` or choose **Use original bucket**. Penelope checks the [bucket name](https://docs.cloud.google.com/storage/docs/buckets#naming) locally. Confirm that the bucket exists and you have permission to use it before running a [transfer command](https://docs.cloud.google.com/sdk/gcloud/reference/transfer/jobs/create). Penelope only previews commands. The mock app comments out every command.

For a complete test, start with the empty list and choose **Create backup**. Select **BigQuery**, **demo-analytics**, **events**, and **Recurring snapshot**. Set the RPO to 24 hours, the RTO to 60 minutes, and the interval to 12 hours. Select **Regional** and **EU**. Choose **Evaluate** to review costs and checks, then **Create**. You can also create a backup directly.

In **Create backup**, hover over, tab to or tap **Compare strategies**. Try changing between **BigQuery** and **Cloud Storage** to see how each strategy treats tables or files. The question marks beside fields explain settings with examples. Press Escape to close an explanation and keep the draft. To try the archiving guidance, set retention to 7 days and **Archive after** to 30 days.

Open **View details** for **events**, choose **Edit backup**, and change the interval. Press Escape and choose **Keep editing**, then **Save changes**. The details should show the new interval. In the sample list, try **media-archive** for path filters, **inventory** for native table snapshots, and **sales** for a finished one-time backup.

Edit [the fixtures](src/mocks/data.ts) to change projects, backups and jobs. [The mock API](src/mocks/api.ts) handles `/api/` requests in the browser. Run `pnpm test` to exercise the generated client and the app against it. To use the demo offline, open `demo/output/Penelope.html` after building it with `node demo/build.mjs`.

## Trying the library in another Vue tool

From this directory, run `pnpm --filter @company/ui pack --pack-destination /tmp`. The prepack script builds the library. pnpm replaces the workspace source exports with the compiled JavaScript and declarations. Install the resulting tarball in a Vue 3.5 application with `pnpm add /tmp/company-ui-0.1.0.tgz`. Import `@company/ui/styles.css` once in the application entry point.

The package name and color palette are provisional. Before distributing a release, choose the organization scope and private registry. Keep component code in the package, add reusable examples to the catalog, and document breaking changes to props, events, slots or CSS variables in the release notes.
