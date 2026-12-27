import { UiInput } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiInput",
  component: UiInput,
  tags: ["autodocs"],
  args: { label: "Display name", hint: "Visible to your team", required: false },
  render: (args) => ({
    components: { UiInput },
    setup() {
      return { args };
    },
    template: `<UiInput v-bind="args" placeholder="Alex Morgan"/>`,
  }),
} satisfies Meta<typeof UiInput>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = { args: { help: "Use the name your teammates will recognize in the project list." } };
export const Invalid: Story = {
  args: { label: "Work email", type: "email", modelValue: "alex@", error: "Enter a complete email address." },
  render: (args) => ({
    components: { UiInput },
    setup: () => ({ args }),
    template: '<UiInput v-bind="args" readonly/>',
  }),
};
