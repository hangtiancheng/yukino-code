import type { BrowserWindow, Rectangle } from "electron";

type ZoomWindow = Pick<
  BrowserWindow,
  | "getBounds"
  | "getMinimumSize"
  | "isMaximized"
  | "maximize"
  | "unmaximize"
  | "setBounds"
>;

function matches(bounds: Rectangle, area: Rectangle): boolean {
  return (
    Math.abs(bounds.x - area.x) <= 1 &&
    Math.abs(bounds.y - area.y) <= 1 &&
    Math.abs(bounds.width - area.width) <= 1 &&
    Math.abs(bounds.height - area.height) <= 1
  );
}

export function createWindowZoom(
  window: ZoomWindow,
  platform: NodeJS.Platform,
  workArea: (bounds: Rectangle) => Rectangle,
) {
  if (platform !== "darwin") {
    return {
      isMaximized: () => window.isMaximized(),
      toggle() {
        if (window.isMaximized()) {
          window.unmaximize();
        } else {
          window.maximize();
        }
      },
    };
  }

  // Native zoom is unreliable for frameless macOS windows.
  let saved: { bounds: Rectangle; area: Rectangle } | undefined;
  return {
    isMaximized() {
      const bounds = window.getBounds();
      return matches(bounds, workArea(bounds));
    },
    toggle() {
      const bounds = window.getBounds();
      const area = workArea(bounds);
      if (!matches(bounds, area)) {
        saved = { bounds, area };
        window.setBounds(area);
        return;
      }
      const previous = saved;
      saved = undefined;
      if (previous && matches(previous.area, area)) {
        window.setBounds(previous.bounds);
        return;
      }
      const [minWidth, minHeight] = window.getMinimumSize();
      const width = Math.max(minWidth, Math.round(area.width * 0.8));
      const height = Math.max(minHeight, Math.round(area.height * 0.8));
      window.setBounds({
        x: area.x + Math.round((area.width - width) / 2),
        y: area.y + Math.round((area.height - height) / 2),
        width,
        height,
      });
    },
  };
}
