import { UiAppShell, UiPageHeader } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiAppShell",
  component: UiAppShell,
  tags: ["autodocs"],
  parameters: { layout: "fullscreen" },
  render: (args) => ({
    components: { UiAppShell, UiPageHeader },
    setup() {
      return { args };
    },
    template: `<UiAppShell><template #brand>Company UI</template><template #actions>Alex Morgan</template><UiPageHeader title="Projects"/></UiAppShell>`,
  }),
} satisfies Meta<typeof UiAppShell>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
