import { UiSelect } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiSelect",
  component: UiSelect,
  tags: ["autodocs"],
  args: { label: "Region", options: ["Europe", "Asia", "Americas"], required: true },
} satisfies Meta<typeof UiSelect>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const Loading: Story = { args: { loading: true } };
