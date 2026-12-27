import { UiHelp } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiHelp",
  component: UiHelp,
  tags: ["autodocs"],
  args: { label: "About private projects", showLabel: false },
  render: (args) => ({
    components: { UiHelp },
    setup: () => ({ args }),
    template: '<UiHelp v-bind="args">Only invited team members can open a private project.</UiHelp>',
  }),
} satisfies Meta<typeof UiHelp>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const WithLabel: Story = { args: { showLabel: true } };
