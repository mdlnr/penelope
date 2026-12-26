import { UiTabs } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { ref, watch } from "vue";

const meta = {
  title: "Components/UiTabs",
  component: UiTabs,
  tags: ["autodocs"],
  args: {
    modelValue: "overview",
    label: "Project sections",
    items: [
      { label: "Overview", value: "overview" },
      { label: "Settings", value: "settings" },
    ],
  },
  render: (args) => ({
    components: { UiTabs },
    setup() {
      const model = ref(args.modelValue);
      watch(
        () => args.modelValue,
        (value) => (model.value = value),
      );
      return { args, model };
    },
    template: `<UiTabs v-bind="args" v-model="model"><template #overview>Project overview</template><template #settings>Project settings</template></UiTabs>`,
  }),
} satisfies Meta<typeof UiTabs>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
