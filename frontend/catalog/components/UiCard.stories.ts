import { UiCard } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiCard",
  component: UiCard,
  tags: ["autodocs"],
  args: { flush: false },
  render: (args) => ({
    components: { UiCard },
    setup() {
      return { args };
    },
    template: `<UiCard v-bind="args"><template #header>Analytics</template>Europe<template #footer>Last updated today</template></UiCard>`,
  }),
} satisfies Meta<typeof UiCard>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
