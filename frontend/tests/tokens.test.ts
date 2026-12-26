import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";

const tokens = readFileSync(new URL("../packages/ui/src/tokens.css", import.meta.url), "utf8");

function luminance(hex: string) {
  const full = hex.length === 3 ? [...hex].map((c) => c + c).join("") : hex;
  const [red, green, blue] = [0, 2, 4].map((i) => {
    const channel = parseInt(full.slice(i, i + 2), 16) / 255;
    return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4;
  });
  return 0.2126 * red + 0.7152 * green + 0.0722 * blue;
}

describe.each(["light", "dark"])("%s theme", (theme) => {
  const block = tokens.split(`[data-theme="${theme}"]`)[1].split("}")[0];
  const palette = Object.fromEntries(
    [...tokens.split("}")[0].matchAll(/--ui-([a-z-]+):\s*#([\da-f]+);/gi)].map(([, name, hex]) => [name, hex]),
  );
  const resolved = block.replace(/var\(--ui-([a-z-]+)\)/g, (_, name) => {
    if (!palette[name]) throw new Error(`Unknown palette color: ${name}`);
    return "#" + palette[name];
  });
  const colors = Object.fromEntries(
    [...resolved.matchAll(/--ui-([a-z-]+):\s*#([\da-f]+);/gi)].map(([, name, hex]) => [name, luminance(hex)]),
  );
  it.each([
    ["ink", "surface"],
    ["muted", "surface"],
    ["muted", "canvas"],
    ["primary", "surface"],
    ["on-primary", "primary"],
    ["on-primary", "primary-hover"],
    ["on-danger", "danger"],
    ["info", "info-bg"],
    ["success", "success-bg"],
    ["warning", "warning-bg"],
    ["danger", "danger-bg"],
  ])("maintains text contrast for %s on %s", (text, background) => {
    const pair = [colors[text], colors[background]];
    expect((Math.max(...pair) + 0.05) / (Math.min(...pair) + 0.05)).toBeGreaterThanOrEqual(4.5);
  });
});
