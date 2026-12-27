<script setup lang="ts">
import logo from "@/assets/penelope_48.png";
import Notifications from "@/components/common/Notifications.vue";
import { locale, t, useLanguagePreference } from "@/i18n";
import { usePrincipalStore } from "@/stores";
import { UiAppShell, UiBadge, UiLocaleProvider, UiSelect } from "@company/ui";
import { BookOpen } from "@lucide/vue";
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
        <router-link to="/" class="flex items-center gap-3 max-sm:gap-1">
          <img :class="{ 'max-[24rem]:hidden': mock }" :src="logo" width="36" height="36" alt="" />
          {{ title }}
        </router-link>
        <UiBadge v-if="mock" tone="warning" class="tracking-normal" :title="t('app.resetHelp')">
          {{ t("app.mock") }}<span class="hidden lg:inline">· {{ t("app.reset") }}</span>
        </UiBadge>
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
@media (max-width: 24rem) {
  :deep(.ui-app-bar-inner) {
    gap: var(--ui-space-2);
  }
  :deep(.ui-app-actions) {
    flex-shrink: 0;
  }
  :deep(.ui-brand) {
    font-size: var(--ui-text-md);
  }
}
</style>
