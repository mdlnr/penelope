import { UiPageHeader } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiPageHeader",
  component: UiPageHeader,
  tags: ["autodocs"],
  args: { title: "Projects" },
  render: (args) => ({
    components: { UiPageHeader },
    setup() {
      return { args };
    },
    template: `<UiPageHeader v-bind="args">Manage your team’s projects.</UiPageHeader>`,
  }),
} satisfies Meta<typeof UiPageHeader>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
