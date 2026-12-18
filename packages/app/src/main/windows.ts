import {
  createApplicationMenu,
  registerApplicationMenu,
} from "@main/application-menu";
import type { YukinoBridge } from "@main/yukino-bridge";
import {
  type BrowserWindow,
  Menu,
  MessageChannelMain,
  screen,
  type Rectangle,
} from "electron";

function monitorBounds(workspace: BrowserWindow): Rectangle {
  const bounds = workspace.getBounds();
  const area = screen.getDisplayMatching(bounds).workArea;
  const width = 328;
  const height = 116;
  const right = bounds.x + bounds.width + 12;
  const left = bounds.x - width - 12;
  const x =
    right + width <= area.x + area.width
      ? right
      : left >= area.x
        ? left
        : area.x + area.width - width - 16;
  return {
    width,
    height,
    x: Math.max(area.x, x),
    y: Math.max(area.y, Math.min(bounds.y, area.y + area.height - height)),
  };
}

function reveal(window: BrowserWindow): void {
  if (window.isMinimized()) {
    window.restore();
  }
  window.show();
  window.focus();
}

export function installWindows(
  createWindow: (monitor?: Rectangle) => BrowserWindow,
  bridge: Promise<YukinoBridge>,
  development: boolean,
  openExternal: (url: string) => void,
): () => void {
  let workspace: BrowserWindow | undefined;
  const menu = createApplicationMenu(
    development,
    openExternal,
    () => workspace,
  );
  Menu.setApplicationMenu(menu);

  return function showWorkspace(): void {
    if (workspace) {
      reveal(workspace);
      return;
    }
    const window = createWindow();
    workspace = window;
    registerApplicationMenu(window, menu);
    const { webContents } = window;
    const ready = bridge.then((instance) => {
      if (!webContents.isDestroyed()) {
        instance.registerIpc(webContents);
      }
    });
    webContents.ipc.handle("yukino:ready", () => ready);

    let monitor: BrowserWindow | undefined;
    function connect(): void {
      if (!monitor || monitor.isDestroyed() || webContents.isDestroyed()) {
        return;
      }
      const { port1, port2 } = new MessageChannelMain();
      webContents.postMessage("monitor:port", null, [port1]);
      monitor.webContents.postMessage("monitor:port", null, [port2]);
    }
    webContents.on("did-finish-load", connect);
    webContents.ipc.on("monitor:open", (event) => {
      if (event.senderFrame !== webContents.mainFrame) {
        return;
      }
      if (monitor) {
        reveal(monitor);
        return;
      }
      const mini = createWindow(monitorBounds(window));
      monitor = mini;
      mini.webContents.on("did-finish-load", connect);
      mini.webContents.ipc.on("monitor:show-workspace", (request) => {
        if (request.senderFrame === mini.webContents.mainFrame) {
          reveal(window);
        }
      });
      mini.once("closed", () => {
        monitor = undefined;
      });
    });
    window.once("closed", () => {
      workspace = undefined;
      monitor?.destroy();
    });
  };
}
