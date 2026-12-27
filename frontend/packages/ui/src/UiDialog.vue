<script setup lang="ts">
import { X } from "@lucide/vue";
import {
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogOverlay,
  DialogPortal,
  DialogRoot,
  DialogTitle,
} from "reka-ui";

import UiButton from "./UiButton.vue";
import UiProgress from "./UiProgress.vue";
import { useUiLocale } from "./i18n/useUiLocale";

const { messages } = useUiLocale();

defineOptions({ inheritAttrs: false });
const props = withDefaults(
  defineProps<{
    title: string;
    description?: string;
    size?: "sm" | "md" | "lg";
    persistent?: boolean;
    loading?: boolean;
  }>(),
  { size: "md" },
);
const open = defineModel<boolean>({ required: true });

function guardDismiss(event: Event) {
  if (props.persistent) event.preventDefault();
}
</script>

<template>
  <DialogRoot v-model:open="open">
    <DialogPortal>
      <DialogOverlay class="ui-overlay" />
      <DialogContent
        class="ui-dialog"
        :data-size="size"
        v-bind="{ ...(!description ? { 'aria-describedby': undefined } : {}), ...$attrs }"
        @escape-key-down="guardDismiss"
        @interact-outside="guardDismiss"
      >
        <header class="ui-dialog-header">
          <slot name="icon" />
          <div class="ui-dialog-heading">
            <div class="ui-dialog-title">
              <DialogTitle
                ><slot name="title">{{ title }}</slot></DialogTitle
              >
              <slot name="title-extra" />
            </div>
            <DialogDescription v-if="description">{{ description }}</DialogDescription>
          </div>
          <DialogClose v-if="!persistent" as-child>
            <UiButton variant="ghost" size="icon" :aria-label="messages.dialog.close"
              ><X aria-hidden="true"
            /></UiButton>
          </DialogClose>
        </header>
        <UiProgress v-if="loading" />
        <div v-if="$slots.default" class="ui-dialog-body" :aria-busy="loading || undefined"><slot /></div>
        <footer v-if="$slots.footer" class="ui-dialog-footer"><slot name="footer" /></footer>
      </DialogContent>
    </DialogPortal>
  </DialogRoot>
</template>
