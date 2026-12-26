<script setup lang="ts">
import { Copy } from "@lucide/vue";
import { defineAsyncComponent } from "vue";

const ChartExample = defineAsyncComponent(() => import("./ChartExample.vue"));
defineEmits<{ copy: [value: string] }>();
const colors = [
  ["sand", "Sand", "Backgrounds and text"],
  ["deep-purple", "Deep purple", "Backgrounds and text"],
  ["white", "White", "Backgrounds, text and logos"],
  ["black", "Black", "Text"],
  ["teal", "Green teal", "Backgrounds, text and logos"],
  ["purple", "Purple", "Headlines, icons and actions"],
  ["light-teal", "Light green teal", "Backgrounds"],
  ["lavender", "Lavender", "Backgrounds"],
  ["logo-red", "Red", "one.O logo only"],
] as const;
const palettes = ["purple", "teal"] as const;
const styles = getComputedStyle(document.documentElement);
const value = (name: string) => styles.getPropertyValue("--ui-" + name).trim();
</script>

<template>
  <section>
    <h2>one.O colors</h2>
    <div class="colors">
      <button
        v-for="[token, name, usage] in colors"
        :key="token"
        :style="{ background: 'var(--ui-' + token + ')' }"
        :class="{ inverse: ['deep-purple', 'black', 'purple', 'logo-red'].includes(token) }"
        :aria-label="'Copy ' + name + ' token'"
        @click="$emit('copy', 'var(--ui-' + token + ')')"
      >
        <strong>{{ name }}</strong>
        <span>{{ usage }}</span>
        <code>{{ value(token).toUpperCase() }} <Copy :size="16" aria-hidden="true" /></code>
      </button>
    </div>
    <h2>Typography</h2>
    <div class="pair type">
      <article>
        <div class="headline">
          Neulis Sans<br />
          Semi Bold
        </div>
        <span>Headlines</span>
      </article>
      <article>
        <div>
          Source Sans 3<br />
          Regular
        </div>
        <span>Body copy</span>
      </article>
    </div>
    <p>Headlines use Poppins SemiBold when Neulis Sans is unavailable.</p>
    <h2>Charts</h2>
    <div class="pair">
      <ChartExample v-for="palette in palettes" :key="palette" :palette="palette" @copy="$emit('copy', $event)" />
    </div>
  </section>
</template>

<style scoped>
section {
  padding-bottom: 48px;
}
h2 {
  font: 600 var(--ui-text-lg) / 1.3 var(--ui-font-heading);
  margin: 32px 0 16px;
}
h2:first-child {
  margin-top: 12px;
}
.colors,
.pair {
  display: grid;
  gap: 16px;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 215px), 1fr));
}
.pair {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 420px), 1fr));
}
.type {
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 290px), 1fr));
}
button,
article {
  border-radius: var(--ui-radius-lg);
  padding: 18px;
  color: var(--ui-black);
  font: inherit;
}
button {
  display: flex;
  flex-direction: column;
  cursor: pointer;
  border: 1px solid transparent;
  text-align: left;
  font-size: 1rem;
}
button:first-child {
  border-color: var(--ui-purple);
}
button.inverse {
  color: var(--ui-white);
}
button:hover code {
  text-decoration: underline;
}

strong {
  font-size: 1.35rem;
  font-weight: 750;
}
code {
  display: flex;
  align-items: center;
  justify-content: space-between;
  width: 100%;
  margin-top: 24px;
  font: var(--ui-text-sm) var(--ui-mono);
}
article {
  background: var(--ui-white);
  text-align: center;
  padding: 48px 12px;
}
article div {
  font: 400 clamp(2rem, 4vw, 3rem) / 1.25 var(--ui-font);
}
.headline {
  font-family: var(--ui-font-heading);
  font-weight: 600;
  letter-spacing: -0.03em;
}
article span {
  display: block;
  margin-top: 32px;
  color: var(--ui-purple);
  font-size: 1.25rem;
}
p {
  color: var(--ui-muted);
}
</style>
