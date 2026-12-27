import { computed, watch } from "vue";
import { createI18n } from "vue-i18n";

import de from "./de.json";
import en from "./en.json";

type Messages = typeof en;
export type MessageKey = { [K in keyof Messages]: `${K}.${keyof Messages[K] & string}` }[keyof Messages];

export const i18n = createI18n({
  legacy: false,
  globalInjection: false,
  locale: "en",
  fallbackLocale: "en",
  messages: { en, de: de satisfies Messages },
});

// The application and its presentation helpers share the same reactive composer.
export const locale = i18n.global.locale;
export function t(key: MessageKey, params: Record<string, unknown> | number = {}) {
  return i18n.global.t(key, typeof params === "number" ? { count: params } : params);
}

export const date = computed(() => new Intl.DateTimeFormat(locale.value, { dateStyle: "medium" }));
export const time = computed(() => new Intl.DateTimeFormat(locale.value, { timeStyle: "medium" }));
export const dateTime = computed(
  () => new Intl.DateTimeFormat(locale.value, { dateStyle: "medium", timeStyle: "medium" }),
);

const preference = "penelope.locale";
export function useLanguagePreference() {
  try {
    const saved = localStorage.getItem(preference);
    if (saved === "en" || saved === "de") locale.value = saved;
  } catch {
    // The standalone demo can run with storage disabled.
  }
  watch(locale, (value) => {
    try {
      localStorage.setItem(preference, value);
    } catch {
      // A blocked write only affects persistence across reloads.
    }
  });
}
