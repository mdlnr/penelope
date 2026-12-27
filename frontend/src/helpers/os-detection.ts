// Match Windows platform tokens without interpreting "Darwin" as Windows.
export function detectOperatingSystem(): "windows" | "unix" {
  return /\bwin(?:dows|32|64)\b/i.test(navigator.userAgent) ? "windows" : "unix";
}
