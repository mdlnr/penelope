import { type UiMessages, uiEn } from "@company/ui";

// Brackets expose clipping and unlocalized strings in the component previews.
function expand(text: string) {
  return `⟦${text.replace(/[aeiou]/gi, "$&$&")}⟧`;
}

function pseudoMessage(value: string | ((...args: string[]) => string)) {
  return typeof value === "string" ? expand(value) : (...args: string[]) => expand(value(...args));
}

export const pseudo = Object.fromEntries(
  Object.entries(uiEn).map(([group, entries]) => [
    group,
    Object.fromEntries(Object.entries(entries).map(([key, value]) => [key, pseudoMessage(value)])),
  ]),
) as UiMessages;
