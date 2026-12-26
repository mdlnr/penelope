import { UiTagsInput } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { ref, watch } from "vue";

function useTeams(args: { modelValue?: string[] }) {
  const teams = ref(args.modelValue);
  watch(
    () => args.modelValue,
    (value) => (teams.value = value),
  );
  return teams;
}

const meta = {
  title: "Components/UiTagsInput",
  component: UiTagsInput,
  tags: ["autodocs"],
  args: { modelValue: ["Engineering", "Data"], label: "Teams", hint: "Press Enter to add a team or paste a list." },
  render: (args) => ({
    components: { UiTagsInput },
    setup() {
      return { args, model: useTeams(args) };
    },
    template: `<UiTagsInput v-bind="args" v-model="model"/>`,
  }),
} satisfies Meta<typeof UiTagsInput>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const CopyAndPaste: Story = {
  args: {
    modelValue: ["Engineering", "Data Science", "Operations"],
    label: "Available teams",
    hint: "Use Copy all or press Ctrl+C or ⌘C in the empty input.",
  },
  render: (args) => ({
    components: { UiTagsInput },
    setup() {
      return { args, source: useTeams(args), target: ref(["Engineering"]) };
    },
    template: `<div style="display:grid;gap:1.5rem">
      <UiTagsInput v-bind="args" v-model="source" />
      <UiTagsInput label="Selected teams" v-model="target"
        hint="Paste here. Separate values with commas, semicolons, tabs or new lines. Duplicates are skipped." />
    </div>`,
  }),
};
