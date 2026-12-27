import { t } from "@/i18n";
import Notification from "@/models/notification";

const copyToClipboard = async (value: string | undefined, addNotification: (_: Notification) => void) => {
  if (!value) return;
  try {
    await navigator.clipboard.writeText(value);
  } catch {
    addNotification(new Notification({ message: t("copy.failure"), color: "error" }));
    return;
  }
  addNotification(new Notification({ message: t("copy.success"), color: "success" }));
};

export { copyToClipboard };
