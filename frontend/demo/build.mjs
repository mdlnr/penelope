import { mkdir, writeFile } from "node:fs/promises";
import { build } from "vite";

// Keep the demo independent of Penelope's backend and of the catalog build.
const output = new URL("./output/", import.meta.url);
const result = await build({
  base: "./",
  mode: "mock",
  build: {
    write: false,
    modulePreload: false,
    assetsInlineLimit: 1000000,
    rolldownOptions: { output: { codeSplitting: false, format: "es" } },
  },
});
const assets = (Array.isArray(result) ? result[0] : result).output;
const js = assets.find((asset) => asset.type === "chunk").code;
const css = assets
  .filter((asset) => asset.fileName.endsWith(".css"))
  .map((asset) => asset.source)
  .join("\n");
const html = `<!doctype html>
<html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Penelope · Demo</title><style>${css}</style></head>
<body><div id="app"></div>
<script type="module">${js.replaceAll("</script", "<\\/script")}</script></body></html>`;
await mkdir(output, { recursive: true });
await writeFile(new URL("Penelope.html", output), html);
