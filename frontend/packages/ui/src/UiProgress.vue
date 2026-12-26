<script setup lang="ts">
withDefaults(defineProps<{ label?: string; value?: number }>(), { label: "Loading" });
</script>

<template>
  <progress class="ui-progress" :aria-label="label" :value="value" max="100" />
</template>
