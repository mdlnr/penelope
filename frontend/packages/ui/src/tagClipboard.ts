const separator = /[,;\t\r\n]/;

// Keep one value per line, quoting paths that contain list separators as in CSV.
export function formatTags(tags: string[]) {
  if (tags.length === 1 && !separator.test(tags[0])) return tags[0];
  return tags
    .map((tag) =>
      separator.test(tag) || tag.includes('"') || tag !== tag.trim() ? `"${tag.replaceAll('"', '""')}"` : tag,
    )
    .join("\n");
}

export function parseTagList(text: string) {
  // Leave ordinary single-value pastes to the browser, including caret and selection handling.
  if (!separator.test(text)) return;

  const tags = new Set<string>();
  const fields = / *"((?:[^"]|"")*)" *(?=[,;\t\r\n]|$)|[^,;\t\r\n]+/g;
  for (const [raw, quoted] of text.matchAll(fields)) {
    const tag = quoted === undefined ? raw.trim() : quoted.replaceAll('""', '"');
    if (tag.trim()) tags.add(tag);
  }
  return tags;
}
