import { UiTagsInput } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { ref, watch } from "vue";

const meta = {
  title: "Components/UiTagsInput",
  component: UiTagsInput,
  tags: ["autodocs"],
  args: { modelValue: ["Engineering", "Data"], label: "Teams", hint: "Press Enter to add a team." },
  render: (args) => ({
    components: { UiTagsInput },
    setup() {
      const model = ref(args.modelValue);
      watch(
        () => args.modelValue,
        (value) => (model.value = value),
      );
      return { args, model };
    },
    template: `<UiTagsInput v-bind="args" v-model="model"/>`,
  }),
} satisfies Meta<typeof UiTagsInput>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
