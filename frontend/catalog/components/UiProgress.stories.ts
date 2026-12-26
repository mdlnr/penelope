import { UiProgress } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiProgress",
  component: UiProgress,
  tags: ["autodocs"],
  args: { label: "Uploading", value: 60 },
  argTypes: { value: { control: { type: "range", min: 0, max: 100 } } },
} satisfies Meta<typeof UiProgress>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const Indeterminate: Story = { args: { value: undefined } };
