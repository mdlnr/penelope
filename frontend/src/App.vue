<script setup lang="ts">
import logo from "@/assets/penelope_48.png";
import Notifications from "@/components/common/Notifications.vue";
import { locale, t, useLanguagePreference } from "@/i18n";
import { usePrincipalStore } from "@/stores";
import { UiAppShell, UiBadge, UiLocaleProvider, UiSelect } from "@company/ui";
import { Activity, Archive, BookOpen } from "@lucide/vue";
import { watchEffect } from "vue";

const principalStore = usePrincipalStore();
const { VITE_APP_TITLE: name, VITE_ENV: environment } = import.meta.env;
const title = environment && environment !== "prod" ? `${name} (${environment})` : name;
const mock = import.meta.env.MODE === "mock";
useLanguagePreference();
const languages = [
  { value: "en", label: "English" },
  { value: "de", label: "Deutsch" },
];
watchEffect(() => {
  document.documentElement.lang = locale.value;
  document.title = mock ? `${title} · ${t("app.mock")}` : title;
});
</script>

<template>
  <UiLocaleProvider :locale="locale">
    <UiAppShell>
      <template #brand>
        <div class="brand-identity">
          <router-link to="/" class="flex items-center gap-3 max-sm:gap-1">
            <img :class="{ 'max-[26rem]:hidden': mock }" :src="logo" width="36" height="36" alt="" />
            {{ title }}
          </router-link>
          <UiBadge v-if="mock" tone="warning" class="tracking-normal" :title="t('app.resetHelp')">
            {{ t("app.mock") }}<span class="hidden lg:inline">· {{ t("app.reset") }}</span>
          </UiBadge>
        </div>
        <nav v-if="principalStore.principal.isValid()" class="sections">
          <router-link to="/"><Archive :size="17" aria-hidden="true" />{{ t("backup.title") }}</router-link>
          <router-link to="/health"><Activity :size="18" aria-hidden="true" />{{ t("health.nav") }}</router-link>
        </nav>
      </template>
      <template #actions>
        <UiSelect
          v-model="locale"
          :label="t('app.language')"
          hide-label
          required
          :placeholder="t('app.language')"
          :options="languages"
        />
        <a
          href="https://github.com/ottogroup/penelope/wiki"
          target="_blank"
          rel="noopener noreferrer"
          class="flex items-center gap-2"
          :aria-label="t('app.documentation')"
        >
          <BookOpen :size="18" aria-hidden="true" />
          <span class="hidden sm:inline">{{ t("app.documentation") }}</span>
        </a>
        <span class="max-[27rem]:hidden max-w-[25vw] truncate text-muted-foreground" :class="{ 'max-sm:hidden': mock }">
          {{ principalStore.principal.getEmail() }}
        </span>
      </template>
      <router-view />
      <Notifications />
    </UiAppShell>
  </UiLocaleProvider>
</template>

<style scoped>
.brand-identity,
.sections,
.sections a {
  display: flex;
  align-items: center;
  gap: var(--ui-space-2);
}
.sections {
  margin-inline-start: var(--ui-space-6);
  gap: var(--ui-space-5);
  font: 600 var(--ui-text-md) var(--ui-font);
  letter-spacing: normal;
  color: var(--ui-muted);
}
.sections a {
  min-height: 4.25rem;
  padding-inline: var(--ui-space-1);
  white-space: nowrap;
}
.sections a:hover,
.sections [aria-current] {
  color: var(--ui-primary);
  text-decoration: none;
  box-shadow: inset 0 -3px var(--ui-primary);
}
@media (max-width: 62rem) {
  :deep(.ui-app-bar-inner) {
    flex-wrap: wrap;
    row-gap: 0;
    padding-top: var(--ui-space-2);
  }
  :deep(.ui-brand) {
    display: contents;
  }
  .sections {
    order: 1;
    flex-basis: 100%;
    margin-inline: 0;
  }
  .sections a {
    min-height: 2.75rem;
  }
}

@media (max-width: 26rem) {
  :deep(.ui-app-bar-inner) {
    column-gap: var(--ui-space-2);
  }
  :deep(.ui-app-actions) {
    flex-shrink: 0;
  }
  :deep(.ui-app-actions select) {
    padding-inline: var(--ui-space-2) 1.5rem;
  }
  :deep(.ui-app-actions .ui-select-icon) {
    inset-inline-end: var(--ui-space-1);
  }
  :deep(.ui-brand) {
    font-size: var(--ui-text-md);
  }
}
</style>
