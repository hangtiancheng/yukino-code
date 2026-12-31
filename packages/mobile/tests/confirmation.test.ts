import { expect, it, vi } from "vitest";
import { createConfirmation, type Confirmation } from "~/lib/confirmation";

const prompt = {
  testID: "rewind",
  title: "Restore checkpoint?",
  message: "This may overwrite your changes.",
  action: "Code and conversation",
  alternative: { testID: "rewind-conversation", label: "Conversation only" },
  destructive: true,
};

function setup() {
  const show = vi.fn<(value?: Confirmation) => void>();
  const controller = createConfirmation(show);
  function current() {
    const value = show.mock.lastCall?.[0];
    if (!value) throw new Error("Expected a pending confirmation");
    return value;
  }
  return { ...controller, show, current };
}

it.each(["cancel", "alternative", "confirm"] as const)(
  "settles only once when the user chooses %s",
  async (choice) => {
    const { confirm, show, current } = setup();
    const result = confirm(prompt);
    const dialog = current();
    expect(dialog).toMatchObject(prompt);
    dialog.choose(choice);
    dialog.choose("confirm");
    await expect(result).resolves.toBe(choice);
    expect(show).toHaveBeenCalledTimes(2);
    expect(show).toHaveBeenLastCalledWith();
  },
);

it("rejects overlapping requests and ignores taps from a previous dialog", async () => {
  const { confirm, current } = setup();
  const first = confirm(prompt);
  const previous = current();
  await expect(
    confirm({ ...prompt, message: "Another request" }),
  ).resolves.toBe("cancel");
  expect(current()).toBe(previous);
  previous.choose("cancel");
  await expect(first).resolves.toBe("cancel");

  const second = confirm(prompt);
  previous.choose("confirm");
  current().choose("alternative");
  await expect(second).resolves.toBe("alternative");
});

it("cancels a pending request when its owner unmounts", async () => {
  const { confirm, dispose, current } = setup();
  const result = confirm(prompt);
  const dialog = current();
  dispose();
  dialog.choose("confirm");
  await expect(result).resolves.toBe("cancel");
});
