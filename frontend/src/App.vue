<script setup lang="ts">
import logo from "@/assets/penelope_48.png";
import Notifications from "@/components/common/Notifications.vue";
import { usePrincipalStore } from "@/stores";
import { UiAppShell } from "@company/ui";
import { BookOpen } from "@lucide/vue";

const principalStore = usePrincipalStore();
const { VITE_APP_TITLE: name, VITE_ENV: environment } = import.meta.env;
const title = environment && environment !== "prod" ? `${name} (${environment})` : name;
document.title = title;
</script>

<template>
  <UiAppShell>
    <template #brand>
      <router-link to="/" class="flex items-center gap-3">
        <img :src="logo" width="36" height="36" alt="" />
        {{ title }}
      </router-link>
    </template>
    <template #actions>
      <a
        href="https://github.com/ottogroup/penelope/wiki"
        target="_blank"
        rel="noopener noreferrer"
        class="flex items-center gap-2"
        aria-label="Documentation"
      >
        <BookOpen :size="18" aria-hidden="true" />
        <span class="hidden sm:inline">Documentation</span>
      </a>
      <span class="max-w-[30vw] truncate text-muted-foreground">{{ principalStore.principal.getEmail() }}</span>
    </template>
    <router-view />
    <Notifications />
  </UiAppShell>
</template>
