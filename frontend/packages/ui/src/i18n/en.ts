export const en = {
  shell: { skip: "Skip to content" },
  dialog: { close: "Close dialog" },
  field: { help: (label: string) => `Help for ${label}` },
  progress: { loading: "Loading" },
  select: { loading: "Loading…", placeholder: "Select…" },
  table: {
    loading: "Loading…",
    loadingLabel: (label: string) => `Loading ${label}`,
    empty: "No results",
    rowsPerPage: "Rows per page",
    range: (from: string, to: string, total: string) => `${from}–${to} of ${total}`,
    previousPage: "Previous page",
    nextPage: "Next page",
  },
  tags: {
    remove: (tag: string, label: string) => `Remove ${tag} from ${label}`,
    placeholder: "Type or paste",
    addMore: "Add more…",
    copy: "Copy all",
    copyLabel: (label: string) => `Copy all ${label}`,
    copied: "Copied",
    copiedLabel: (label: string) => `Copied all ${label}.`,
    copyFailed: "Copy unavailable. Focus the empty input and press Ctrl+C or ⌘C.",
    clear: "Clear",
    clearLabel: (label: string) => `Clear ${label}`,
  },
  toast: {
    label: "Notification",
    viewport: (hotkey: string) => `Notifications (${hotkey})`,
    dismiss: "Dismiss notification",
  },
};

export type UiMessages = typeof en;
export type UiMessageOverrides = { [K in keyof UiMessages]?: Partial<UiMessages[K]> };
