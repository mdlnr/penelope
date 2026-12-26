import { UiField } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

const meta = {
  title: "Components/UiField",
  component: UiField,
  tags: ["autodocs"],
  args: { label: "Project color", hint: "Choose a custom color." },
  render: (args) => ({
    components: { UiField },
    setup() {
      return { args };
    },
    template: `<UiField v-bind="args" v-slot="{id,describedby}"><input type="color" :id="id" :aria-describedby="describedby"/></UiField>`,
  }),
} satisfies Meta<typeof UiField>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
