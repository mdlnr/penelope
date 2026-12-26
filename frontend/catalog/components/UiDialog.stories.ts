import { UiButton, UiDialog, UiInput } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { ref, watch } from "vue";

const meta = {
  title: "Components/UiDialog",
  component: UiDialog,
  tags: ["autodocs"],
  args: { modelValue: false, title: "New project", description: "Choose a unique name.", size: "md" },
  render: (args) => ({
    components: { UiDialog, UiButton, UiInput },
    setup() {
      const model = ref(args.modelValue);
      watch(
        () => args.modelValue,
        (value) => (model.value = value),
      );
      return { args, model };
    },
    template: `<UiButton @click="model=true">New project</UiButton><UiDialog v-bind="args" v-model="model"><UiInput label="Project name"/><template #footer><UiButton variant="outline" @click="model=false">Cancel</UiButton></template></UiDialog>`,
  }),
} satisfies Meta<typeof UiDialog>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
