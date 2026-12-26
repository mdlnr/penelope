import { UiDataTable } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";

type Project = { name: string; region: string };
const meta = {
  title: "Components/UiDataTable",
  component: UiDataTable<Project>,
  tags: ["autodocs"],
  args: {
    label: "Projects",
    columns: [
      { key: "name", label: "Project" },
      { key: "region", label: "Region" },
    ],
    rows: [
      { name: "Analytics", region: "Europe" },
      { name: "Inventory", region: "Asia" },
    ],
    rowKey: (row: Project) => row.name,
    query: "",
    loading: false,
  },
} satisfies Meta<typeof UiDataTable<Project>>;
export default meta;
type Story = StoryObj<typeof meta>;
export const Default: Story = {};
export const Empty: Story = { args: { rows: [] } };
export const Loading: Story = { args: { loading: true } };
