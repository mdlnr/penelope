import type { Meta, StoryObj } from "@storybook/vue3-vite";

import Projects from "./Projects.vue";

const meta = { title: "Patterns/Projects", component: Projects, args: { loading: false } } satisfies Meta<
  typeof Projects
>;
export default meta;
type Story = StoryObj<typeof meta>;
export const ManageProjects: Story = {};
export const Loading: Story = { args: { loading: true } };
