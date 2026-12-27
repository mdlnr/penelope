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
  if (!name) return "Enter a bucket name.";
  if (name.length < 3) return "Use at least 3 characters for the bucket name.";
  if (name.includes("/")) return "Enter a bucket name without a folder or object path.";
  if (!/^[a-z0-9][a-z0-9._-]*[a-z0-9]$/.test(name))
    return "Use lowercase letters, numbers, dots, dashes or underscores. Start and end with a letter or number.";
  const parts = name.split(".");
  if (name.length > 222 || parts.some((part) => !part.length || part.length > 63))
    return "Use 3 to 63 characters, or up to 222 with dots and 1 to 63 characters per part.";
  if (parts.length === 4 && parts.every((part) => /^\d{1,3}$/.test(part) && Number(part) <= 255))
    return "Enter a bucket name instead of an IP address.";
  if (/^goog|g[o0][o0]gle/.test(name)) return "This bucket name contains a reserved term.";
  return "";
}

export function transferPreview(source: string, destination: string) {
  const from = bucketName(source);
  const to = bucketName(destination);
  const error = bucketError(to) || (from === to ? "Choose a destination different from the backup bucket." : "");
  if (bucketError(from) || error) return { error, command: "" };
  const transfer = `gcloud transfer jobs create gs://${from} gs://${to}`;
  return { error: "", command: import.meta.env.MODE === "mock" ? "# " + transfer : transfer };
}
