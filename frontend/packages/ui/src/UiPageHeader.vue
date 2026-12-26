<script setup lang="ts">
defineProps<{ title: string }>();
</script>

<template>
  <div class="ui-page-header">
    <div>
      <h1>{{ title }}</h1>
      <slot />
    </div>
    <div v-if="$slots.actions" class="ui-actions"><slot name="actions" /></div>
  </div>
</template>
