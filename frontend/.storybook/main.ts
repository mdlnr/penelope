import type { StorybookConfig } from "@storybook/vue3-vite";

export default {
  stories: ["../catalog/**/*.stories.ts"],
  addons: ["@storybook/addon-docs", "@storybook/addon-a11y"],
  framework: {
    name: "@storybook/vue3-vite",
    options: { builder: { viteConfigPath: "catalog/vite.config.ts" } },
  },
} satisfies StorybookConfig;
