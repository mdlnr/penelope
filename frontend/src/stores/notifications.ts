import { ApiError } from "@/models/api";
import Notification from "@/models/notification";
import { defineStore } from "pinia";
import { Ref, ref } from "vue";

type genericError = { error: { code: number; message: string } };
const isGenericError = (err: unknown): err is genericError =>
  !!err &&
  typeof err === "object" &&
  "error" in err &&
  Object.prototype.hasOwnProperty.call(err, "error") &&
  typeof err.error === "object" &&
  err.error !== null &&
  Object.prototype.hasOwnProperty.call(err.error, "code") &&
  Object.prototype.hasOwnProperty.call(err.error, "message");

export const useNotificationsStore = defineStore("notifications", () => {
  const notifications = ref<Notification[]>([]);
  const errorMessage: Ref<string> = ref("");

  function handleError(err: string | genericError | ApiError) {
    console.error(typeof err, err);

    let message;
    if (err instanceof ApiError) {
      message = `Api call finished with status code ${err.status} and message: ${err.message}`;
    } else if (isGenericError(err)) {
      message = `Api call finished with status code ${err.error.code} and message: ${err.error.message}`;
    } else {
      message = "Error during api call: " + err;
    }

    addNotification(
      new Notification({
        message: message,
        color: "error",
      }),
    );
  }

  function showURLLengthExceededNotification(maxLength: number) {
    addNotification(
      new Notification({
        message: `Current selection exceed the maximum URL length of ${maxLength} characters and
          selection could not be applied.`,
        color: "error",
      }),
    );
  }

  function addNotification(n: Notification) {
    n.id = crypto.randomUUID();
    notifications.value.push(n);
  }

  function removeNotification(id: string) {
    const removedIdx = notifications.value.findIndex((x) => x.id === id);
    if (removedIdx >= 0) notifications.value.splice(removedIdx, 1);
  }

  function setErrorMessage(m: string) {
    errorMessage.value = m;
  }

  function clearErrorMessage() {
    errorMessage.value = "";
  }

  return {
    notifications,
    errorMessage,
    addNotification,
    handleError,
    removeNotification,
    setErrorMessage,
    clearErrorMessage,
    showURLLengthExceededNotification,
  };
});
