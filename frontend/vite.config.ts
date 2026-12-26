import tailwindcss from "@tailwindcss/vite";
import vuePlugin from "@vitejs/plugin-vue";
import fs from "fs";
import { URL, fileURLToPath } from "node:url";
import path from "path";
import { defineConfig } from "vite";

let viteProxyRequestHeaders = {};
try {
  // Load the custom headers from the vite.local-http-headers.json file for local requests.
  viteProxyRequestHeaders = JSON.parse(fs.readFileSync(path.resolve("vite.local-http-headers.json"), "utf-8"));
} catch {
  console.log("Did not load vite.local-http-headers.json file.");
}

// https://vitejs.dev/config/
export default defineConfig({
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
    proxy: {
      "/api": {
        target: "http://localhost:8081",
        changeOrigin: true,
        headers: viteProxyRequestHeaders,
      },
    },
  },
});
