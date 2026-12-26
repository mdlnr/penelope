import { UiBadge } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiBadge",
  component: UiBadge,
  tags: ["autodocs"],
  args: { tone: "success", dot: true },
  argTypes: { tone: { control: "select", options: ["neutral", "info", "success", "warning", "danger"] } },
  render: (args) => ({
    components: { UiBadge },
    setup() {
      return { args };
    },
    template: `<UiBadge v-bind="args">Active</UiBadge>`,
  }),
} satisfies Meta<typeof UiBadge>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const Statuses: Story = {
  render: () => ({
    components: { UiBadge },
    setup: () => ({
      statuses: { Active: "success", Pending: "warning", Failed: "danger", Draft: "neutral", Running: "info" },
    }),
    template: `<div v-for="dot in [true,false]" :key="String(dot)" style="display:flex;gap:10px;flex-wrap:wrap;margin-bottom:12px"><UiBadge v-for="(tone,label) in statuses" :key="label" :tone="tone" :dot="dot">{{label}}</UiBadge></div>`,
  }),
};
