import type { UiMessages } from "./en";

export const de: UiMessages = {
  shell: { skip: "Zum Inhalt springen" },
  dialog: { close: "Dialog schließen" },
  field: { help: (label) => `Hilfe zu „${label}“` },
  progress: { loading: "Wird geladen" },
  select: { loading: "Wird geladen…", placeholder: "Auswählen…" },
  table: {
    loading: "Wird geladen…",
    loadingLabel: (label) => `Laden von „${label}“`,
    empty: "Keine Ergebnisse",
    rowsPerPage: "Zeilen pro Seite",
    range: (from, to, total) => `${from}–${to} von ${total}`,
    previousPage: "Vorherige Seite",
    nextPage: "Nächste Seite",
  },
  tags: {
    remove: (tag, label) => `„${tag}“ aus „${label}“ entfernen`,
    placeholder: "Eingeben oder einfügen",
    addMore: "Weitere hinzufügen…",
    copy: "Alle kopieren",
    copyLabel: (label) => `Alle kopieren („${label}“)`,
    copied: "Kopiert",
    copiedLabel: (label) => `Alle Einträge aus „${label}“ kopiert.`,
    copyFailed: "Kopieren nicht möglich. Das leere Eingabefeld auswählen und Strg+C oder ⌘C drücken.",
    clear: "Leeren",
    clearLabel: (label) => `„${label}“ leeren`,
  },
  toast: {
    label: "Benachrichtigung",
    viewport: (hotkey) => `Benachrichtigungen (${hotkey})`,
    dismiss: "Benachrichtigung schließen",
  },
};
