<script setup lang="ts">
import { CircleHelp } from "@lucide/vue";
import { TooltipArrow, TooltipContent, TooltipPortal, TooltipProvider, TooltipRoot, TooltipTrigger } from "reka-ui";
import { ref, watch } from "vue";

const props = defineProps<{ label: string; showLabel?: boolean; description?: string }>();
const open = ref(false);
const side = ref<"top" | "left">("top");
let clicked = false;

function toggle() {
  // The first tap or click should also work if hover or keyboard focus opened help first.
  clicked = !clicked;
  open.value = clicked;
}

watch(open, (visible, _, onCleanup) => {
  if (!visible) clicked = false;
  if (!visible || !props.showLabel || !window.matchMedia) return;
  const landscape = window.matchMedia("(min-width: 32rem) and (max-height: 32rem)");
  const position = () => (side.value = landscape.matches ? "left" : "top");
  position();
  landscape.addEventListener("change", position);
  onCleanup(() => landscape.removeEventListener("change", position));
});
</script>

<template>
  <TooltipProvider :delay-duration="250">
    <TooltipRoot v-model:open="open" disable-closing-trigger>
      <TooltipTrigger type="button" class="ui-help" :aria-label="label" @click="toggle">
        <CircleHelp :size="15" aria-hidden="true" />
        <span v-if="showLabel">{{ label }}</span>
      </TooltipTrigger>
      <TooltipPortal>
        <TooltipContent
          class="ui-help-content"
          :aria-label="description"
          :side="side"
          :collision-padding="12"
          :side-offset="4"
          :arrow-padding="10"
        >
          <div aria-hidden="true"><slot /></div>
          <TooltipArrow class="ui-help-arrow" :width="14" :height="7" />
        </TooltipContent>
      </TooltipPortal>
    </TooltipRoot>
  </TooltipProvider>
</template>
