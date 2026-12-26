import { UiButton } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiButton",
  component: UiButton,
  tags: ["autodocs"],
  args: { variant: "primary", size: "md", loading: false, disabled: false },
  render: (args) => ({
    components: { UiButton },
    setup() {
      return { args };
    },
    template: `<UiButton v-bind="args">Save changes</UiButton>`,
  }),
} satisfies Meta<typeof UiButton>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const Loading: Story = { args: { loading: true } };
export const Disabled: Story = { args: { disabled: true } };
export const Variants: Story = {
  render: () => ({
    components: { UiButton },
    template:
      '<div style="display:flex;gap:12px;flex-wrap:wrap"><UiButton>New project</UiButton><UiButton variant="outline">Save</UiButton><UiButton variant="ghost">View projects</UiButton><UiButton variant="danger">Delete</UiButton></div>',
  }),
};
