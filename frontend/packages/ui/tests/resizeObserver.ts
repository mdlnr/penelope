import { vi } from "vitest";

// jsdom has no layout engine. Exercise the real Reka components without measuring their anchors.
export function stubResizeObserver() {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
}

export function stubTooltipLayout() {
  stubResizeObserver();
  // Floating UI checks for native top-layer elements. jsdom's :modal selector recurses into itself.
  const matches = Element.prototype.matches;
  vi.spyOn(Element.prototype, "matches").mockImplementation(function (this: Element, selector) {
    return selector === ":modal" ? false : matches.call(this, selector);
  });
}
