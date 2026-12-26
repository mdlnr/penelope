# Penelope frontend

Penelope consumes [@company/ui](packages/ui/README.md) through a pnpm workspace. The library owns shared components and semantic tokens. API requests, permissions, backup rules and chart configuration belong to Penelope.

## Development

Use Node.js 24 LTS and the pnpm version pinned in package.json. Run commands from the frontend directory.

| Command | Purpose |
| --- | --- |
| `pnpm install --frozen-lockfile` | Install the app and workspace dependencies |
| `pnpm catalog` | Open the standalone catalog on the URL printed by Vite |
| `pnpm serve` | Run Penelope on port 9051 with the API proxy targeting port 8081 |
| `pnpm test` | Run the component and workflow tests |
| `pnpm ui:build` | Build the library and generate type declarations |
| `pnpm catalog:build` | Type-check and build the catalog into catalog/dist |
| `pnpm build` | Type-check and bundle Penelope |

The catalog runs independently of the backend. Its sample projects live in memory. Use the theme switcher to review light and dark states, check keyboard focus and test long labels at narrow widths.

## Trying the library in another Vue tool

From this directory, run `pnpm --filter @company/ui pack --pack-destination /tmp`. The prepack script builds the library. pnpm replaces the workspace source exports with the compiled JavaScript and declarations. Install the resulting tarball in a Vue 3.5 application with `pnpm add /tmp/company-ui-0.1.0.tgz`. Import `@company/ui/styles.css` once in the application entry point.

The package name and color palette are provisional. Before distributing a release, choose the organization scope and private registry. Keep component code in the package, add reusable examples to the catalog, and document breaking changes to props, events, slots or CSS variables in the release notes.
