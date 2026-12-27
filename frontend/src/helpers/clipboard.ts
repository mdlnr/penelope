import Notification from "@/models/notification";

const copyToClipboard = async (value: string | undefined, addNotification: (_: Notification) => void) => {
  if (!value) return;
  try {
    await navigator.clipboard.writeText(value);
  } catch {
    addNotification(
      new Notification({ message: "Could not copy. Select the text to copy it manually.", color: "error" }),
    );
    return;
  }
  addNotification(new Notification({ message: "Copied to clipboard!", color: "success" }));
};

export { copyToClipboard };
