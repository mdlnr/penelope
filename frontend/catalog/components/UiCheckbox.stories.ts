import { UiCheckbox } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiCheckbox",
  component: UiCheckbox,
  tags: ["autodocs"],
  args: { label: "Send weekly updates", disabled: false },
} satisfies Meta<typeof UiCheckbox>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
