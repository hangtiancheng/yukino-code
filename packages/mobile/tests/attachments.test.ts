import { expect, it } from "vitest";
import { draftContent } from "#/lib/draft";
import { finishUpload, type DraftImage } from "#/hooks/use-image-uploads";
import { displayMessage } from "~/lib/chat";

const picked: DraftImage[] = ["a", "b"].map((clientId) => ({
  clientId,
  uri: "file://" + clientId,
  name: clientId,
  base64: "aW1hZ2U=",
}));

it("keeps paths out of the draft and includes each ready image in selection order", () => {
  const first = finishUpload(
    picked,
    { clientId: "a", path: "/a.png" },
    "Failed",
  );
  expect(first[0].base64).toBeUndefined();
  expect(draftContent("look", first)).toBe("");
  const ready = finishUpload(
    first,
    { clientId: "b", path: "/with spaces/b.jpg" },
    "Failed",
  );
  expect(draftContent(" look ", ready)).toBe(
    "look\n@/a.png\n'@/with spaces/b.jpg'",
  );
  expect(draftContent("", ready)).toBe("@/a.png\n'@/with spaces/b.jpg'");
  expect(draftContent("  \u200B", [])).toBe("");
});

it("blocks failed drafts and ignores stale upload replies after removal or retry", () => {
  const failed = finishUpload(
    picked,
    { clientId: "a", message: "Invalid image" },
    "Failed",
  );
  expect(failed[0].message).toBe("Invalid image");
  expect(draftContent("look", failed)).toBe("");
  expect(
    finishUpload(failed.slice(1), { clientId: "a", path: "late" }, "Failed"),
  ).toEqual(failed.slice(1));
  expect(
    finishUpload(failed, { clientId: "a", path: "late" }, "Failed"),
  ).toEqual(failed);
});

it("shows an image label instead of the internal upload path on replay", () => {
  const path =
    "/data/work space/file-history/upload-70573355-e673-4ed3-8c67-5b63e9c7bf8d-image.jpg";
  const text = draftContent("look", [{ ...picked[0], path }]);
  expect(displayMessage(text)).toBe("look\n[Image]");
  expect(text).toContain(path);
});

it("hides reminders in mixed prompts and truncated previews without removing code", () => {
  expect(displayMessage("Question\n<system-reminder>internal")).toBe(
    "Question",
  );
  expect(
    displayMessage("Ask <system-reminder>private</system-reminder>here"),
  ).toBe("Ask here");
  expect(displayMessage("Show `<system-reminder>` and <div>")).toBe(
    "Show `<system-reminder>` and <div>",
  );
});
