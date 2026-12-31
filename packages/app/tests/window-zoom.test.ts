import { createWindowZoom } from "@main/window-zoom.ts";
import { expect, test, vi } from "vitest";

const area = { x: -1200, y: 24, width: 1200, height: 660 };
const normal = { x: -1100, y: 50, width: 900, height: 600 };

function createWindow(initial = normal) {
  let bounds = initial;
  return {
    getBounds: () => bounds,
    getMinimumSize: () => [880, 540],
    setBounds: vi.fn((next: Partial<typeof area>) => {
      bounds = { ...bounds, ...next };
    }),
    isMaximized: vi.fn(() => false),
    maximize: vi.fn(),
    unmaximize: vi.fn(),
  };
}

test.each(["linux", "win32"] as const)(
  "uses native maximization and restoration on %s",
  (platform) => {
    const window = createWindow();
    const zoom = createWindowZoom(window, platform, () => area);
    zoom.toggle();
    expect(window.maximize).toHaveBeenCalledOnce();
    window.isMaximized.mockReturnValue(true);
    expect(zoom.isMaximized()).toBe(true);
    zoom.toggle();
    expect(window.unmaximize).toHaveBeenCalledOnce();
    expect(window.setBounds).not.toHaveBeenCalled();
  },
);

test("macOS restores the most recent normal bounds after a manual resize", () => {
  const window = createWindow();
  const zoom = createWindowZoom(window, "darwin", () => area);
  zoom.toggle();
  expect(window.getBounds()).toEqual(area);
  expect(zoom.isMaximized()).toBe(true);
  window.setBounds(normal);
  window.setBounds({ width: 950 });
  zoom.toggle();
  zoom.toggle();
  expect(window.getBounds()).toEqual({ ...normal, width: 950 });
  expect(zoom.isMaximized()).toBe(false);
});

test("macOS restores an initially zoomed window within the current display", () => {
  const window = createWindow({ ...area, y: area.y + 1 });
  const zoom = createWindowZoom(window, "darwin", () => area);
  expect(zoom.isMaximized()).toBe(true);
  zoom.toggle();
  expect(zoom.isMaximized()).toBe(false);
  expect(window.getBounds()).toEqual({
    x: -1080,
    y: 84,
    width: 960,
    height: 540,
  });
  expect(window.unmaximize).not.toHaveBeenCalled();
});
