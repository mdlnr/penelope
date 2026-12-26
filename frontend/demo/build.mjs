import { mkdir, readFile, writeFile } from "node:fs/promises";
import { build } from "vite";

// Keep the demo independent of Penelope's backend and of the catalog build.
const output = new URL("./output/", import.meta.url);
const result = await build({
  base: "./",
  define: { "import.meta.env.VITE_APP_TITLE": JSON.stringify("Penelope · Demo") },
  plugins: [
    {
      name: "demo-history",
      enforce: "pre",
      transform(source, id) {
        if (!id.endsWith("/src/router/index.ts")) return;
        // Memory history supports both file URLs and a local preview server.
        return source
          .replaceAll("createWebHistory", "createMemoryHistory")
          .replace("export default router;", 'router.push("/"); export default router;');
      },
    },
  ],
  build: {
    write: false,
    modulePreload: false,
    assetsInlineLimit: 1000000,
    rollupOptions: { output: { inlineDynamicImports: true, format: "iife" } },
  },
});
const assets = (Array.isArray(result) ? result[0] : result).output;
const js = assets.find((asset) => asset.type === "chunk").code;
const css = assets
  .filter((asset) => asset.fileName.endsWith(".css"))
  .map((asset) => asset.source)
  .join("\n");
const mock = await readFile(new URL("./sample-data.js", import.meta.url), "utf8");
const html = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Penelope · Demo</title><style>${css}</style></head>
<body><div style="background:#fff0cf;color:#704200;padding:6px;text-align:center;font:13px system-ui">Local demo · Sample data only · Reload to reset</div>
<div id="app"></div><script>${mock}</script>
<script>${js.replaceAll("</script", "<\\/script")}</script></body></html>`;
await mkdir(output, { recursive: true });
await writeFile(new URL("Penelope.html", output), html);
