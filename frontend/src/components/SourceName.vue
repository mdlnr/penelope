<script setup lang="ts">
defineProps<{ value: string }>();
</script>

<template>
  <!-- Give dataset names natural line breaks without inserting characters into copied identifiers. -->
  <template v-for="(part, index) in value.split('_')" :key="index">
    <template v-if="index">_<wbr /></template>{{ part }}
  </template>
</template>
