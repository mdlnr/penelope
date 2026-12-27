# @company/ui

Version 0.1.0 provides Vue 3.5 components, framework-independent CSS tokens, and optional Tailwind CSS v4 utilities. The components use native form controls and Reka UI for dialogs, tabs, toasts, and tag editing. The package has no router, application store, API client, or global plugin.

## Use in a Vue app

In this workspace, depend on `"@company/ui": "workspace:*"`. For another app, run `pnpm --filter @company/ui pack --pack-destination /tmp` from the frontend directory, then run `pnpm add /tmp/company-ui-0.1.0.tgz` in the consuming app. The tarball contains compiled ES modules and type declarations.

Import the styles once in your entry point.

```ts
import "@company/ui/styles.css";
```

Use named imports in each component. The following example submits a labeled form from a dialog footer.

```vue
<script setup lang="ts">
import { UiButton, UiDialog, UiInput } from "@company/ui";
import { ref, useId } from "vue";

const emit = defineEmits<{ create: [name: string] }>();
const formId = useId();
const open = ref(false);
const name = ref("");

function submit() {
  emit("create", name.value);
  name.value = "";
  open.value = false;
}
</script>

<template>
  <UiButton @click="open = true">New project</UiButton>
  <UiDialog v-model="open" title="New project" size="sm">
    <form :id="formId" @submit.prevent="submit">
      <UiInput v-model="name" label="Project name" required />
    </form>
    <template #footer>
      <UiButton variant="outline" @click="open = false">Cancel</UiButton>
      <UiButton :form="formId" type="submit">Create project</UiButton>
    </template>
  </UiDialog>
</template>
```

## Localization

Components work in English without setup. Wrap a subtree in `UiLocaleProvider` to change the language at runtime. It uses Vue injection and adds no DOM wrapper. The nearest provider supplies the locale and messages, including for dialogs rendered through a portal.

```vue
<script setup lang="ts">
import { UiLocaleProvider, type UiMessageOverrides, UiTagsInput } from "@company/ui";
import { ref } from "vue";

const locale = ref("de-DE");
const teams = ref(["Engineering"]);
const wording = {
  tags: { remove: (tag, label) => `Aus „${label}“ entfernen: ${tag}` },
} satisfies UiMessageOverrides;
</script>

<template>
  <UiLocaleProvider :locale="locale" :messages="wording">
    <UiTagsInput v-model="teams" label="Teams" />
  </UiLocaleProvider>
</template>
```

- The library supplies [English](src/i18n/en.ts) and [German](src/i18n/de.ts) text for its own controls, including accessible names and live announcements. Valid locale tags such as `de-AT` retain their regional settings for table sorting, search and pagination numbers. Other languages use the English catalog. Invalid tags fall back to `en`.
- Pass a partial `UiMessageOverrides` to replace individual defaults, or a full `UiMessages` for another language. The built-in catalogs are exported as `uiEn` and `uiDe`. The table range callback receives three formatted strings. Translate the whole phrase so their order can vary.
- `useUiLocale()` returns computed `locale` and `messages` refs. Use them in shared components. Keep the application’s translator, language preference, document `lang`, field labels, validation and domain-specific data formatting in the consuming app.
- In Storybook, switch the language in the toolbar to check library text. **Components → UiLocaleProvider** demonstrates a nested provider controlled by the story’s own locale and message props.

## Themes and CSS

Light is the default. Set `data-theme="dark"` or `data-theme="light"` on the document element so dialogs and notifications rendered outside the app root inherit the same palette. Override tokens after the stylesheet import. Apps using other frameworks can import just `@company/ui/tokens.css`.

| Purpose              | Examples                                                                                        |
| -------------------- | ----------------------------------------------------------------------------------------------- |
| Surfaces and borders | `--ui-canvas`, `--ui-surface`, `--ui-subtle`, `--ui-border`, `--ui-input-border`                |
| Copy and actions     | `--ui-ink`, `--ui-muted`, `--ui-primary`, `--ui-on-primary`, `--ui-primary-hover`, `--ui-focus` |
| Feedback             | `--ui-info`, `--ui-success`, `--ui-warning`, `--ui-danger` and matching `-bg` tokens            |
| Typography           | `--ui-font`, `--ui-mono`, `--ui-text-xs` through `--ui-text-xl`                                 |
| Layout               | `--ui-space-1` through `--ui-space-6`, `--ui-space-8`, `--ui-radius`, `--ui-control-height`     |

For Tailwind CSS v4, use the following imports in the application stylesheet instead of the JavaScript style import. The bridge exposes utilities such as `bg-surface`, `text-muted-foreground`, and `border-border`. Component styles ship as CSS and need no source scanning.

```css
@import "tailwindcss";
@import "@company/ui/styles.css";
@import "@company/ui/tailwind.css";
```

## Component contracts

| Component        | Public interface                                                                                                                                                                                   |
| ---------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| UiLocaleProvider | Required `locale` and optional `messages` overrides. Wrap the subtree that should use this locale.                                                                                                 |
| UiAppShell       | `#brand`, `#actions`, and main content. Includes a skip link.                                                                                                                                      |
| UiPageHeader     | `title` renders the page heading. Use `#actions` for page-level controls and the default slot for context.                                                                                         |
| UiCard           | Optional `#header` and `#footer`. Set `flush` to remove body padding around tables.                                                                                                                |
| UiButton         | `variant` accepts primary, outline, ghost, or danger. `size` accepts md, sm, or icon. Defaults to `type="button"`. `loading` disables clicks. Give every icon-only button an accessible name.      |
| UiBadge          | `tone` accepts neutral, info, success, warning, or danger. Optional `dot`. Include readable status text.                                                                                           |
| UiField          | Requires `label`. The default slot exposes `id` and `describedby` to connect a custom control to its label and help.                                                                               |
| UiHelp           | Provide a `label` for the button and brief, non-interactive content in the default slot. Use `showLabel` for a visible trigger label and `description` for a spoken version of structured content. |
| UiInput          | `v-model` emits strings, or numbers for `type="number"`. Clearing a number emits `undefined`. Optional `#prefix`.                                                                                  |
| UiTextarea       | String `v-model`. Pass native attributes such as `rows` and `readonly`.                                                                                                                            |
| UiSelect         | String `v-model`. Pass `options` as strings or `Choice` objects with `label`, `value`, and optional `disabled`. Empty selection emits `undefined`.                                                 |
| UiCheckbox       | Boolean `v-model`, `label`, optional `hint`, `hideLabel`, and `disabled`.                                                                                                                          |
| UiTagsInput      | String-array `v-model`. Enter, comma, and blur commit a value. Supports [copying and pasting lists](#copying-and-pasting-tags). `@pending-change` reports whether there is uncommitted input.      |
| UiDialog         | Boolean `v-model`, required `title`, optional `description`, `size` sm/md/lg, `loading`, `#icon`, `#title`, `#title-extra` and `#footer`. Use `persistent` to block outside dismissal and Escape.  |
| UiTabs           | String `v-model`, `items: Choice[]`, `label`, and slots named by value or a default slot receiving `item`. Tab values in `keepMounted` retain state after the first visit.                         |
| UiToasts         | Pass a list of `ToastMessage` objects with stable `id`, `message`, optional `tone` and `duration` in milliseconds. Remove each item by ID on `@dismiss`.                                           |
| UiProgress       | Optional accessible `label`. Omit `value` for indeterminate work or pass a percentage.                                                                                                             |
| UiEmptyState     | `title`, optional `description`, decorative `#icon`, and default slot for the next action.                                                                                                         |
| UiDataTable      | Required `label`, `columns`, `rows`, and `rowKey`. Supports `query`, `loading`, `pageSize`, and a custom `#empty` state.                                                                           |

Always supply a label for form controls. `hideLabel` keeps the label accessible. Inputs, selects, and textareas support native HTML constraints such as `required`. A field's `error` message replaces its hint. Application code owns validation beyond native constraints.

Use `hint` for essential instructions and `help` for an optional example or explanation on a visible field label. `UiField`, `UiInput`, `UiSelect`, `UiTextarea` and `UiTagsInput` support both. Hover over the help button, focus it with Tab or tap it to read the explanation. Escape dismisses the tooltip while keeping the surrounding dialog open.

## Copying and pasting tags

Use **Copy all** or press Ctrl+C (⌘C on Mac) with the empty text input focused to copy committed tags, one per line. Selecting text in a draft copies just that text.

Paste a list separated by commas, semicolons, tabs or line breaks. New tags are appended in order, ignoring blanks and exact duplicates. Spaces inside names are preserved. Wrap a value in double quotes if it contains a separator, for example `"Sales, Europe",Operations`. Pasting a single plain value edits the draft as usual.

## Tables

```vue
<script setup lang="ts">
import { type TableColumn, UiBadge, UiDataTable } from "@company/ui";

type Team = { id: string; name: string; active: boolean };
defineProps<{ rows: Team[]; search: string }>();
const columns: TableColumn<Team>[] = [
  { key: "name", label: "Team" },
  { key: "status", label: "Status", value: (row) => (row.active ? "Active" : "Paused") },
];
</script>

<template>
  <UiDataTable label="Teams" :rows="rows" :columns="columns" :query="search" :row-key="(row) => row.id">
    <template #status="{ row, value }">
      <UiBadge :tone="row.active ? 'success' : 'warning'">{{ value }}</UiBadge>
    </template>
  </UiDataTable>
</template>
```

Each column uses `row[key]` or its `value(row)` accessor for rendering, filtering, and sorting. A slot matching the column key receives `row` and `value`. Set `sortable: false` on action columns. Selection state belongs to the consuming app, which can add a checkbox column and apply domain-specific permissions.

Use `#header-{key}` to replace a heading. It receives the current page’s `rows`, `sortKey`, `ascending`, and `setSort(key, ascending = true)` for custom sort controls. An empty key restores the initial order. Each header and cell has a matching `data-column` attribute. Listen for `@visible-rows` to keep selections on the current page. For filters applied outside the table, change `resetKey` to return to page one without losing the sort order or page size.

For server pagination, provide `total` including zero and pass only the current page as `rows`. Listen for `@page-change` with `{ page, pageSize }`. The first request fires on mount with page 1. Convert to zero-based offsets at the API boundary if needed. The server owns filtering and sorting. The default page size is 25.

For expandable rows, pass `isExpanded(row)` and use `#row-details="{ row }"`. The table renders the content across all columns below the corresponding row. Keep the expansion state in the parent and expose it with `aria-expanded` on the toggle.

## Contributing

Run `pnpm storybook` from the frontend directory to review the components in Storybook without the Penelope API. Run `pnpm test`, `pnpm ui:build`, and `pnpm build-storybook` before packing. Add interaction tests under `packages/ui/tests` and stories under `catalog/components`. Check keyboard focus, narrow layouts, both themes, and loading, empty, and error states.

Keep product-specific data fetching and permissions in the consumer. Treat component props, events, slots, CSS entry points, and semantic tokens as the shared public API. Document breaking changes alongside a version bump and migration example.
