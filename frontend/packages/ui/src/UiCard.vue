<script setup lang="ts">
defineProps<{ flush?: boolean }>();
</script>

<template>
  <div class="ui-card">
    <div v-if="$slots.header" class="ui-card-header"><slot name="header" /></div>
    <div :class="{ 'ui-card-body': !flush }"><slot /></div>
    <div v-if="$slots.footer" class="ui-card-footer"><slot name="footer" /></div>
  </div>
</template>
