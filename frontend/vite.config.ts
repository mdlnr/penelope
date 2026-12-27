import tailwindcss from "@tailwindcss/vite";
import vuePlugin from "@vitejs/plugin-vue";
import fs from "fs";
import { URL, fileURLToPath } from "node:url";
import path from "path";
import { defineConfig } from "vite";

function localHeaders() {
  try {
    return JSON.parse(fs.readFileSync(path.resolve("vite.local-http-headers.json"), "utf-8"));
  } catch {
    console.log("Did not load vite.local-http-headers.json file.");
    return {};
  }
}

// https://vitejs.dev/config/
export default defineConfig(({ mode }) => ({
  plugins: [vuePlugin(), tailwindcss()],
  define: { "process.env": {} },
  resolve: {
    alias: {
      "@": fileURLToPath(new URL("./src", import.meta.url)),
    },
    extensions: [".js", ".json", ".jsx", ".mjs", ".ts", ".tsx", ".vue"],
  },
  server: {
    port: 9051,
    proxy:
      mode === "mock"
        ? undefined
        : {
            "/api": {
              target: "http://localhost:8081",
              changeOrigin: true,
              headers: localHeaders(),
            },
          },
  },
}));
