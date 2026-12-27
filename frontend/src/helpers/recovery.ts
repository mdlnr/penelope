// Accept a bare bucket name or the root URI copied from Cloud Storage.
export function bucketName(value: string) {
  return value
    .trim()
    .replace(/^gs:\/\//i, "")
    .replace(/\/$/, "");
}

// Only bucket names are interpolated into the command. Do not pass paths or shell syntax through.
// https://docs.cloud.google.com/storage/docs/buckets#naming
export function bucketError(name: string) {
  if (!name) return "required";
  if (name.length < 3) return "short";
  if (name.includes("/")) return "path";
  if (!/^[a-z0-9][a-z0-9._-]*[a-z0-9]$/.test(name)) return "syntax";
  const parts = name.split(".");
  if (name.length > 222 || parts.some((part) => !part.length || part.length > 63)) return "length";
  if (parts.length === 4 && parts.every((part) => /^\d{1,3}$/.test(part) && Number(part) <= 255)) return "ip";
  if (/^goog|g[o0][o0]gle/.test(name)) return "reserved";
  return "";
}

export function transferPreview(source: string, destination: string) {
  const from = bucketName(source);
  const to = bucketName(destination);
  const error = bucketError(to) || (from === to ? "source" : "");
  if (bucketError(from) || error) return { error, command: "" } as const;
  const transfer = `gcloud transfer jobs create gs://${from} gs://${to}`;
  return { error: "", command: import.meta.env.MODE === "mock" ? "# " + transfer : transfer } as const;
}
