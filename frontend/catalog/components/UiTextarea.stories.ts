import { UiTextarea } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiTextarea",
  component: UiTextarea,
  tags: ["autodocs"],
  args: { label: "Project description", hint: "Summarize the purpose of this project." },
} satisfies Meta<typeof UiTextarea>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
