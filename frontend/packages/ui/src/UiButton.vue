<script setup lang="ts">
import { LoaderCircle } from "@lucide/vue";

withDefaults(
  defineProps<{
    variant?: "primary" | "outline" | "ghost" | "danger";
    size?: "sm" | "md" | "icon";
    type?: "button" | "submit" | "reset";
    disabled?: boolean;
    loading?: boolean;
  }>(),
  { variant: "primary", size: "md", type: "button" },
);
</script>

<template>
  <button
    class="ui-button"
    :type="type"
    :data-variant="variant"
    :data-size="size"
    :disabled="disabled || loading"
    :aria-busy="loading || undefined"
  >
    <LoaderCircle v-if="loading" class="ui-spin" aria-hidden="true" />
    <slot />
  </button>
</template>
