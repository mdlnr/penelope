import { UiEmptyState } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiEmptyState",
  component: UiEmptyState,
  tags: ["autodocs"],
  args: { title: "No projects found", description: "Try another search or create a project." },
} satisfies Meta<typeof UiEmptyState>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
