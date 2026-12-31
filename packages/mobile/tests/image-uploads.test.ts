import { act, createElement } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, expect, it, vi } from "vitest";
import { IMAGE_UPLOAD_TIMEOUT_MS, RECONNECT_DELAY_MS } from "#/constants";
import { draftContent } from "#/lib/draft";
import { useChat, type ClientMessage } from "~/lib/chat";
import { useImageAttachments } from "~/lib/use-image-attachments";
import { i18n } from "~/lib/i18n";

const { pick, read } = vi.hoisted(() => ({ pick: vi.fn(), read: vi.fn() }));
vi.mock("expo-image-picker", () => ({ launchImageLibraryAsync: pick }));
vi.mock("expo-crypto", () => ({ randomUUID: () => crypto.randomUUID() }));
vi.mock("expo-file-system", () => ({
  File: class {
    size = 10;
    base64 = read;
  },
}));

const photo = {
  uri: "file://image.png",
  fileName: "image.png",
  base64: "YQ==",
};
const cleanups: (() => void)[] = [];
afterEach(() => {
  act(() => {
    for (const cleanup of cleanups.splice(0)) cleanup();
  });
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.resetAllMocks();
});

const update = (action: () => void) =>
  act(() => Promise.resolve().then(action));

async function mount() {
  vi.useFakeTimers();
  vi.stubGlobal("IS_REACT_ACT_ENVIRONMENT", true);
  // The probe renders no host elements. React only needs an event target.
  const window = { HTMLIFrameElement: EventTarget };
  const ownerDocument = Object.assign(new EventTarget(), {
    nodeType: 9,
    defaultView: window,
  });
  vi.stubGlobal("window", Object.assign(window, { document: ownerDocument }));
  const root = createRoot(
    Object.assign(new EventTarget(), {
      nodeType: 11,
      ownerDocument,
    }) as DocumentFragment,
  );
  cleanups.push(() => {
    root.unmount();
  });
  const send = vi.fn<(message: ClientMessage) => boolean>(() => true);
  let chat: ReturnType<typeof useChat>;
  let draft: ReturnType<typeof useImageAttachments>;
  function Probe() {
    chat = useChat();
    draft = useImageAttachments(chat, send);
    return null;
  }
  await update(() => {
    root.render(createElement(Probe));
  });
  const connect = (...values: Parameters<typeof chat.setConnection>[0][]) =>
    update(() => {
      for (const value of values) chat.setConnection(value);
    });
  await connect("connected");
  return {
    send,
    connect,
    get images() {
      return draft.images;
    },
    pick: () => draft.attach(),
    remove: () =>
      update(() => {
        draft.setImages([]);
      }),
    saved: (clientId: string, path: string) =>
      update(() => {
        chat.dispatchMessage({ type: "image_saved", data: { clientId, path } });
      }),
  };
}

const advance = (ms: number) =>
  act(async () => {
    await vi.advanceTimersByTimeAsync(ms);
  });

it("waits for reconnect when the picker returns, then uploads in selection order", async () => {
  const app = await mount();
  const selection = Promise.withResolvers<unknown>();
  pick.mockReturnValue(selection.promise);
  const selecting = app.pick();
  await app.connect("reconnecting");
  await act(async () => {
    selection.resolve({
      assets: [photo, { ...photo, fileName: "b.png", base64: null }],
    });
    await selecting;
  });
  await advance(IMAGE_UPLOAD_TIMEOUT_MS * 2);
  expect(app.images).toHaveLength(2);
  expect(app.images.every((image) => !image.message)).toBe(true);
  expect(app.send).not.toHaveBeenCalled();
  expect(read).not.toHaveBeenCalled();
  read.mockResolvedValue("Yg==");
  await app.connect("connected");
  const [first, second] = app.images;
  expect(app.send).toHaveBeenCalledExactlyOnceWith({
    type: "image_upload",
    data: { clientId: first.clientId, name: first.name, dataBase64: "YQ==" },
  });
  expect(draftContent("look", app.images)).toBe("");
  await app.saved(first.clientId, "/a.png");
  expect(app.send).toHaveBeenLastCalledWith({
    type: "image_upload",
    data: { clientId: second.clientId, name: "b.png", dataBase64: "Yg==" },
  });
  await app.saved(second.clientId, "/b.png");
  expect(draftContent("look", app.images)).toBe("look\n@/a.png\n@/b.png");
  await app.connect("reconnecting", "connected");
  expect(app.send).toHaveBeenCalledTimes(2);
});

it("keeps the upload identity across a lost acknowledgement and a batched reopen", async () => {
  const app = await mount();
  pick.mockResolvedValue({ assets: [photo] });
  await act(app.pick);
  await app.connect("reconnecting", "connected");
  expect(app.send).toHaveBeenCalledTimes(2);
  expect(app.send.mock.calls[1]).toEqual(app.send.mock.calls[0]);
  await app.saved(app.images[0].clientId, "/a.png");
  await advance(IMAGE_UPLOAD_TIMEOUT_MS);
  expect(app.images[0].path).toBe("/a.png");
});

it("retries a socket drop before the connection update and cancels stale attempts", async () => {
  const app = await mount();
  pick.mockResolvedValue({ assets: [photo] });
  app.send.mockReturnValueOnce(false);
  await act(app.pick);
  expect(app.images[0].message).toBeUndefined();
  await app.connect("reconnecting");
  await advance(IMAGE_UPLOAD_TIMEOUT_MS);
  expect(app.send).toHaveBeenCalledTimes(1);
  app.send.mockReturnValueOnce(false);
  await app.connect("connected");
  await advance(RECONNECT_DELAY_MS);
  expect(app.send).toHaveBeenCalledTimes(3);
  expect(app.send.mock.calls[2]).toEqual(app.send.mock.calls[0]);
  await advance(IMAGE_UPLOAD_TIMEOUT_MS);
  expect(app.images[0].message).toBe(i18n.t("images.timeout"));
  await app.connect("reconnecting", "connected");
  expect(app.send).toHaveBeenCalledTimes(3);
});

it("ignores cancelled file reads and never resends removed images", async () => {
  const app = await mount();
  const data = Promise.withResolvers<string>();
  read.mockReturnValue(data.promise);
  pick.mockResolvedValue({ assets: [{ ...photo, base64: null }] });
  await act(app.pick);
  const id = app.images[0].clientId;
  await app.connect("reconnecting");
  await update(() => {
    data.resolve("YQ==");
  });
  await app.remove();
  await app.connect("connected");
  await app.saved(id, "/late");
  expect(app.images).toEqual([]);
  expect(app.send).not.toHaveBeenCalled();
});

it("ends every pending upload on an expired invitation, including a late picker result", async () => {
  const app = await mount();
  pick.mockResolvedValue({ assets: [photo, photo] });
  await act(app.pick);
  await app.connect("unauthorized");
  await act(app.pick);
  expect(app.images).toHaveLength(4);
  expect(
    app.images.every((image) => image.message === i18n.t("workspace.expired")),
  ).toBe(true);
  await advance(IMAGE_UPLOAD_TIMEOUT_MS * 2);
  expect(app.send).toHaveBeenCalledTimes(1);
  expect(vi.getTimerCount()).toBe(0);
});

it("cancels a scheduled retry when the draft is removed", async () => {
  const app = await mount();
  pick.mockResolvedValue({ assets: [photo] });
  app.send.mockReturnValue(false);
  await act(app.pick);
  await app.remove();
  await advance(IMAGE_UPLOAD_TIMEOUT_MS);
  expect(app.send).toHaveBeenCalledTimes(1);
  expect(vi.getTimerCount()).toBe(0);
});

it("keeps a read error visible while the next image uploads", async () => {
  const app = await mount();
  pick.mockResolvedValue({ assets: [{ ...photo, base64: null }, photo] });
  read.mockRejectedValue(new Error("Read failed"));
  await act(app.pick);
  expect(app.images[0].message).toBe(i18n.t("images.readFailed"));
  expect(app.send).toHaveBeenCalledTimes(1);
  await app.saved(app.images[1].clientId, "/second.png");
  expect(app.images[1].path).toBe("/second.png");
  expect(draftContent("look", app.images)).toBe("");
});
