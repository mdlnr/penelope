import { type InjectionKey, computed, inject, provide } from "vue";

import { de } from "./de";
import { type UiMessageOverrides, type UiMessages, en } from "./en";

export type UiLocaleProps = { locale: string; messages?: UiMessageOverrides };

function createLocale(props: UiLocaleProps) {
  const locale = computed(() => {
    try {
      return new Intl.Locale(props.locale).toString();
    } catch {
      return "en";
    }
  });
  const messages = computed<UiMessages>(() => {
    const base = locale.value.split("-")[0] === "de" ? de : en;
    const overrides = props.messages;
    if (!overrides) return base;
    return {
      shell: { ...base.shell, ...overrides.shell },
      dialog: { ...base.dialog, ...overrides.dialog },
      field: { ...base.field, ...overrides.field },
      progress: { ...base.progress, ...overrides.progress },
      select: { ...base.select, ...overrides.select },
      table: { ...base.table, ...overrides.table },
      tags: { ...base.tags, ...overrides.tags },
      toast: { ...base.toast, ...overrides.toast },
    };
  });
  return { locale, messages };
}

const key: InjectionKey<ReturnType<typeof createLocale>> = Symbol("ui-locale");
const defaultLocale = createLocale({ locale: "en" });

export function provideUiLocale(props: UiLocaleProps) {
  provide(key, createLocale(props));
}

export function useUiLocale() {
  return inject(key, defaultLocale);
}
