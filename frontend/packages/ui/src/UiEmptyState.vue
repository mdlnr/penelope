<script setup lang="ts">
defineProps<{ title: string; description?: string }>();
</script>

<template>
  <div class="ui-empty">
    <div v-if="$slots.icon" class="ui-empty-icon" aria-hidden="true"><slot name="icon" /></div>
    <strong>{{ title }}</strong>
    <p v-if="description">{{ description }}</p>
    <slot />
  </div>
</template>
