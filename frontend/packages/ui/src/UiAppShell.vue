<script setup lang="ts">
import { useId } from "vue";

import { useUiLocale } from "./i18n/useUiLocale";

const { messages } = useUiLocale();

const mainId = useId();
</script>

<template>
  <div class="ui-shell">
    <a class="ui-skip-link" :href="'#' + mainId">{{ messages.shell.skip }}</a>
    <header class="ui-app-bar">
      <div class="ui-app-bar-inner">
        <div class="ui-brand"><slot name="brand" /></div>
        <div class="ui-app-actions"><slot name="actions" /></div>
      </div>
    </header>
    <main :id="mainId" class="ui-main" tabindex="-1"><slot /></main>
  </div>
</template>
