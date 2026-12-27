import { UiDataTable, UiLocaleProvider, UiTagsInput } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { ref } from "vue";

const meta = {
  title: "Components/UiLocaleProvider",
  component: UiLocaleProvider,
  tags: ["autodocs"],
  args: { locale: "de-DE" },
  argTypes: { locale: { control: "select", options: ["de-DE", "en-US"] } },
  parameters: {
    docs: {
      description: {
        component:
          "This nested provider follows the locale control. Change it while editing tags or paging through the table. The enclosing Storybook toolbar controls other stories.",
      },
    },
  },
  render: (args) => ({
    components: { UiDataTable, UiLocaleProvider, UiTagsInput },
    setup: () => ({
      args,
      teams: ref(["Design", "Engineering"]),
      rows: [{ name: "Design" }, { name: "Engineering" }, { name: "Marketing" }],
    }),
    template: `<UiLocaleProvider v-bind="args">
      <div :lang="args.locale" style="display:grid;gap:1rem">
        <UiTagsInput v-model="teams" label="Teams" />
        <UiDataTable label="Teams" :columns="[{ key: 'name', label: 'Team' }]" :rows="rows" :row-key="row => row.name" :page-size="2" />
      </div>
    </UiLocaleProvider>`,
  }),
} satisfies Meta<typeof UiLocaleProvider>;

export default meta;
type Story = StoryObj<typeof meta>;
export const German: Story = {};
export const CustomWording: Story = {
  args: { locale: "en-US", messages: { table: { rowsPerPage: "Teams per page" } } },
};
