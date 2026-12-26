import type { Meta, StoryObj } from "@storybook/vue3-vite";

import Foundations from "./Foundations.vue";

const meta = {
  title: "Foundations",
  component: Foundations,
  parameters: { controls: { disable: true } },
} satisfies Meta<typeof Foundations>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Brand: Story = {};
export const Tokens: Story = { args: { tokensOnly: true } };
