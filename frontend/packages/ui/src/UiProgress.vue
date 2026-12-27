<script setup lang="ts">
import { useUiLocale } from "./i18n/useUiLocale";

const { messages } = useUiLocale();
defineProps<{ label?: string; value?: number }>();
</script>

<template>
  <progress class="ui-progress" :aria-label="label ?? messages.progress.loading" :value="value" max="100" />
</template>
