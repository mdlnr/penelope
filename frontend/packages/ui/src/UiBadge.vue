<script setup lang="ts">
import type { Tone } from "./types";

withDefaults(defineProps<{ tone?: Tone; dot?: boolean }>(), { tone: "neutral" });
</script>

<template>
  <span class="ui-badge ui-tone" :data-tone="tone">
    <span v-if="dot" class="ui-dot" aria-hidden="true" />
    <slot />
  </span>
</template>
