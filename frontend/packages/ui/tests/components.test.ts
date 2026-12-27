// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { type VNode, createApp, h, nextTick, ref } from "vue";

import { UiButton, UiCheckbox, UiDialog, UiInput, UiSelect, UiTabs, UiTagsInput } from "../src";
import { stubTooltipLayout } from "./resizeObserver";

const cleanups: (() => void)[] = [];

function mount(render: () => VNode) {
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp({ render });
  app.mount(root);
  cleanups.push(() => {
    app.unmount();
    root.remove();
  });
  return root;
}

afterEach(() => {
  cleanups.splice(0).forEach((cleanup) => cleanup());
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("keeps labels and help connected, reports errors and emits numbers rather than input strings", async () => {
  const update = vi.fn();
  const error = ref("");
  const root = mount(() =>
    h(UiInput, {
      label: "Hours",
      required: true,
      type: "number",
      min: 1,
      hint: "Whole hours",
      error: error.value,
      "onUpdate:modelValue": update,
    }),
  );
  const input = root.querySelector("input")!;
  expect(root.querySelector("label")!.control).toBe(input);
  const description = () => document.getElementById(input.getAttribute("aria-describedby")!)?.textContent;
  expect(description()).toBe("Whole hours");
  expect(input.validity.valueMissing).toBe(true);
  input.value = "0";
  input.dispatchEvent(new Event("input"));
  expect(update).toHaveBeenLastCalledWith(0);
  expect(input.validity.rangeUnderflow).toBe(true);
  input.value = "";
  input.dispatchEvent(new Event("input"));
  expect(update).toHaveBeenLastCalledWith(undefined);
  error.value = "Hours are required";
  await nextTick();
  expect(input.getAttribute("aria-invalid")).toBe("true");
  expect(description()).toBe(error.value);
});

it("offers field help on focus or tap without submitting the form or replacing validation feedback", async () => {
  stubTooltipLayout();
  const submit = vi.fn((event: Event) => event.preventDefault());
  const root = mount(() =>
    h("form", { onSubmit: submit }, [
      h(UiInput, { label: "Hours", help: "Use 24 for a day.", error: "Enter a whole number." }),
      h(UiSelect, { label: "Region", help: "Pick the destination.", options: ["eu"] }),
    ]),
  );
  const input = root.querySelector("input")!;
  const [hours, region] = Array.from(root.querySelectorAll("button"));
  const tooltip = () => document.querySelector('[role="tooltip"]');
  expect(root.querySelector("label")!.control).toBe(input);
  expect(root.querySelector("label button")).toBeNull();
  expect(hours.type).toBe("button");
  expect(hours.getAttribute("aria-label")).toBe("Help for Hours");
  expect(tooltip()).toBeNull();
  hours.focus();
  await vi.waitFor(() => expect(tooltip()?.textContent).toBe("Use 24 for a day."));
  expect(hours.getAttribute("aria-describedby")).toBe(tooltip()?.id);
  expect(document.getElementById(input.getAttribute("aria-describedby")!)?.textContent).toBe("Enter a whole number.");
  hours.click();
  await nextTick();
  expect(tooltip()?.textContent).toBe("Use 24 for a day.");
  input.focus();
  await vi.waitFor(() => expect(tooltip()?.textContent).toBeUndefined());
  region.click();
  await nextTick();
  expect(tooltip()?.textContent).toBe("Pick the destination.");
  region.click();
  await vi.waitFor(() => expect(tooltip()?.textContent).toBeUndefined());
  expect(submit).not.toHaveBeenCalled();
});

it("preserves native form behavior for selects, checkboxes and default buttons", async () => {
  const option = ref<string>();
  const check = vi.fn();
  const root = mount(() =>
    h("form", [
      h(UiSelect, {
        label: "Region",
        modelValue: option.value,
        options: ["eu", { label: "United States", value: "us" }],
        "onUpdate:modelValue": (value) => (option.value = value),
      }),
      h(UiCheckbox, { label: "Subscribe", hideLabel: true, "onUpdate:modelValue": check }),
      h(UiButton, { loading: true }, () => "Save"),
    ]),
  );
  const select = root.querySelector("select")!;
  select.value = "us";
  select.dispatchEvent(new Event("change"));
  await nextTick();
  expect(option.value).toBe("us");
  select.value = "";
  select.dispatchEvent(new Event("change"));
  expect(option.value).toBeUndefined();
  root.querySelector("input")!.click();
  expect(check).toHaveBeenCalledWith(true);
  const button = root.querySelector("button")!;
  expect(button.type).toBe("button");
  expect(button.disabled).toBe(true);
  expect(button.getAttribute("aria-busy")).toBe("true");
});

function mountTags(initial?: string[], disabled = false) {
  const tags = ref(initial);
  const update = vi.fn((value?: string[]) => (tags.value = value));
  const root = mount(() =>
    h(UiTagsInput, {
      label: "Paths",
      disabled,
      modelValue: tags.value,
      "onUpdate:modelValue": update,
    }),
  );
  const input = root.querySelector("input")!;
  function clipboard(type: "copy" | "paste", text = "") {
    const clipboardData = { getData: (format: string) => (format === "text/plain" ? text : ""), setData: vi.fn() };
    const event = Object.assign(new Event(type, { bubbles: true, cancelable: true }), { clipboardData });
    input.dispatchEvent(event);
    return event;
  }
  return { root, input, tags, update, clipboard };
}

it("commits tag input on Enter and blur and provides named removal controls", async () => {
  const { root, input, tags } = mountTags([]);
  expect(root.querySelector("label")!.control).toBe(input);
  input.value = "events";
  input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", cancelable: true }));
  await vi.waitFor(() => expect(tags.value).toEqual(["events"]));
  input.value = "logs";
  input.dispatchEvent(new FocusEvent("blur"));
  await vi.waitFor(() => expect(tags.value).toEqual(["events", "logs"]));
  const remove = root.querySelector<HTMLButtonElement>('[aria-label="Remove events from Paths"]')!;
  expect(remove.hasAttribute("aria-labelledby")).toBe(false);
  remove.click();
  await vi.waitFor(() => expect(tags.value).toEqual(["logs"]));
  root.querySelector<HTMLButtonElement>('[aria-label="Clear Paths"]')!.click();
  await vi.waitFor(() => expect(tags.value).toEqual([]));
});

it("appends spreadsheet cells and delimited tags in one update without losing a draft or adding duplicates", async () => {
  const { clipboard, input, tags, update, root } = mountTags(["logs/"]);
  input.value = "draft";
  const event = clipboard("paste", " logs/ , new folder/; \tarchive/\r\nlogs/\nArchive/\rarchive/,, ");
  expect(event.defaultPrevented).toBe(true);
  await nextTick();
  expect(tags.value).toEqual(["logs/", "new folder/", "archive/", "Archive/"]);
  expect(root.querySelectorAll(".ui-tag")).toHaveLength(4);
  expect(input.value).toBe("draft");
  clipboard("paste", "logs/\narchive/");
  clipboard("paste", "\t ; ,\r\n");
  expect(update).toHaveBeenCalledTimes(1);
  input.dispatchEvent(new FocusEvent("blur"));
  await vi.waitFor(() => expect(tags.value).toEqual(["logs/", "new folder/", "archive/", "Archive/", "draft"]));
});

it("copies one tag per line and pastes quoted paths into an initially unset model", async () => {
  const paths = ["logs/", "folder name/", "one,two/", 'a;"b"/', " leading/"];
  const source = mountTags(paths);
  const target = mountTags();
  const copy = source.clipboard("copy");
  expect(copy.defaultPrevented).toBe(true);
  const text = 'logs/\nfolder name/\n"one,two/"\n"a;""b""/"\n" leading/"';
  expect(copy.clipboardData.setData).toHaveBeenCalledWith("text/plain", text);
  target.clipboard("paste", text);
  await nextTick();
  expect(target.tags.value).toEqual(paths);
  expect(source.update).not.toHaveBeenCalled();
});

it("preserves native clipboard editing and ignores disabled fields", () => {
  const { input, clipboard, update } = mountTags(["logs"]);
  input.value = "partial";
  input.select();
  expect(clipboard("copy").defaultPrevented).toBe(false);
  expect(clipboard("paste", "a single path").defaultPrevented).toBe(false);
  expect(update).not.toHaveBeenCalled();
  expect(mountTags().clipboard("copy").defaultPrevented).toBe(false);
  const disabled = mountTags(["logs"], true);
  expect(disabled.clipboard("paste", "a,b").defaultPrevented).toBe(false);
  expect(disabled.clipboard("copy").defaultPrevented).toBe(false);
  expect(disabled.update).not.toHaveBeenCalled();
  expect(disabled.root.querySelector<HTMLButtonElement>('[aria-label="Copy all Paths"]')!.disabled).toBe(true);
});

it("copies all tags without submitting the form and explains how to copy if clipboard access fails", async () => {
  const writeText = vi.fn().mockResolvedValueOnce(undefined).mockRejectedValueOnce(new Error("Denied"));
  vi.stubGlobal("navigator", { clipboard: { writeText } });
  const { root, update } = mountTags(["logs", "events"]);
  const copy = root.querySelector<HTMLButtonElement>('[aria-label="Copy all Paths"]')!;
  expect(copy.type).toBe("button");
  copy.click();
  expect(writeText).toHaveBeenCalledWith("logs\nevents");
  await vi.waitFor(() => expect(root.querySelector('[role="status"]')?.textContent).toContain("Copied"));
  copy.click();
  await vi.waitFor(() => expect(root.querySelector('[role="status"]')?.textContent).toContain("Ctrl+C"));
  expect(update).not.toHaveBeenCalled();
});

it("labels dialogs and blocks Escape only while persistent", async () => {
  const persistent = ref(true);
  const open = ref(true);
  mount(() =>
    h(
      UiDialog,
      {
        title: "Edit settings",
        description: "Changes affect this project.",
        persistent: persistent.value,
        modelValue: open.value,
        "onUpdate:modelValue": (value) => (open.value = value),
      },
      () => h("button", "Continue"),
    ),
  );
  await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy());
  const dialog = document.querySelector('[role="dialog"]')!;
  expect(document.getElementById(dialog.getAttribute("aria-labelledby")!)?.textContent).toBe("Edit settings");
  expect(document.getElementById(dialog.getAttribute("aria-describedby")!)?.textContent).toBe(
    "Changes affect this project.",
  );
  const escape = () =>
    dialog.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  escape();
  await nextTick();
  expect(open.value).toBe(true);
  persistent.value = false;
  await nextTick();
  escape();
  await vi.waitFor(() => expect(open.value).toBe(false));
});

it("switches named tab panels with the keyboard", async () => {
  const active = ref("source");
  const root = mount(() =>
    h(
      UiTabs,
      {
        label: "Settings",
        items: [
          { label: "Source", value: "source" },
          { label: "Target", value: "target" },
        ],
        modelValue: active.value,
        "onUpdate:modelValue": (value) => (active.value = value),
      },
      { source: () => "First", target: () => "Second" },
    ),
  );
  await nextTick();
  const tabs = root.querySelectorAll<HTMLButtonElement>('[role="tab"]');
  tabs[0].focus();
  tabs[0].dispatchEvent(new KeyboardEvent("keydown", { key: "ArrowRight", bubbles: true, cancelable: true }));
  await vi.waitFor(() => expect(active.value).toBe("target"));
  expect(root.querySelector('[role="tabpanel"]:not([hidden])')?.textContent).toBe("Second");
});

it("mounts retained tabs on first visit and releases other panels when hidden", async () => {
  const active = ref("one");
  const root = mount(() =>
    h(
      UiTabs,
      {
        label: "Settings",
        items: [
          { label: "One", value: "one" },
          { label: "Two", value: "two" },
        ],
        modelValue: active.value,
        keepMounted: ["two"],
      },
      { one: () => h("p", "First"), two: () => h("input") },
    ),
  );
  expect(root.querySelector("input")).toBeNull();
  active.value = "two";
  await nextTick();
  expect(root.querySelector("p")).toBeNull();
  const field = root.querySelector("input")!;
  field.value = "saved locally";
  active.value = "one";
  await vi.waitFor(() => expect(field.closest("[role=tabpanel]")?.hasAttribute("hidden")).toBe(true));
  active.value = "two";
  await vi.waitFor(() => expect(root.querySelector("[role=tabpanel]:not([hidden]) input")).toBe(field));
  expect(root.querySelector("input")).toBe(field);
  expect(field.value).toBe("saved locally");
});
