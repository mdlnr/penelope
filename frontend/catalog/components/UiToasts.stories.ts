import { type ToastMessage, UiButton, UiToasts } from "@company/ui";
import type { Meta, StoryObj } from "@storybook/vue3-vite";
import { ref } from "vue";

const meta = {
  title: "Components/UiToasts",
  component: UiToasts,
  tags: ["autodocs"],
  args: { messages: [] },
  argTypes: { messages: { control: false } },
  render: () => ({
    components: { UiButton, UiToasts },
    setup() {
      const messages = ref<ToastMessage[]>([]);
      let nextId = 0;
      function notify(error: boolean) {
        messages.value.push({
          id: String(++nextId),
          message: error ? "Example error notification" : "Changes saved",
          tone: error ? "danger" : "success",
        });
      }
      return { messages, notify };
    },
    template: `<div style="display:flex;gap:12px"><UiButton variant="outline" @click="notify(false)">Save</UiButton>
 <UiButton variant="danger" @click="notify(true)">Show error</UiButton></div>
 <UiToasts :messages="messages" @dismiss="messages=messages.filter(item=>item.id!==$event)"/>`,
  }),
} satisfies Meta<typeof UiToasts>;
export default meta;
export const Notifications: StoryObj<typeof meta> = {};
