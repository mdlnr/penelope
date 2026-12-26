// Canvas renderers need resolved colors and font names instead of CSS var() expressions.
export function chartStyle(palette: "purple" | "teal", root: Element = document.documentElement) {
  const style = getComputedStyle(root);
  const token = (name: string) => style.getPropertyValue(`--ui-${name}`).trim();
  return {
    color: [1, 2, 3].map((index) => token(`chart-${palette}-${index}`)),
    textStyle: { fontFamily: token("font"), color: token("ink") },
  };
}
