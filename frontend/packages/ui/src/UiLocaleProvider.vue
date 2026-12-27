<script setup lang="ts">
import { type UiLocaleProps, provideUiLocale } from "./i18n/useUiLocale";

const props = defineProps<UiLocaleProps>();
provideUiLocale(props);
</script>

<template>
  <slot />
</template>
