import {
  applicationActionIds,
  applicationActions,
  type ApplicationAction,
} from "@shared/application-actions";
import {
  type BrowserWindow,
  Menu,
  type MenuItemConstructorOptions,
} from "electron";

export function createApplicationMenu(
  development: boolean,
  openExternal: (url: string) => void,
  getWorkspace: () => BrowserWindow | undefined,
): Electron.Menu {
  const mac = process.platform === "darwin";
  const actionItem = (
    action: ApplicationAction,
  ): MenuItemConstructorOptions => {
    const { label, key } = applicationActions[action];
    return {
      id: action,
      label,
      accelerator: key ? `CommandOrControl+${key}` : undefined,
      enabled: false,
      click: () => {
        const window = getWorkspace();
        if (
          window &&
          !window.isDestroyed() &&
          !window.webContents.isLoadingMainFrame()
        ) {
          if (action !== "openMonitor") {
            if (window.isMinimized()) {
              window.restore();
            }
            window.show();
          }
          window.webContents.send("application:action", action);
        }
      },
    };
  };

  const template: MenuItemConstructorOptions[] = [];
  if (mac) {
    template.push({
      label: "Yukino",
      submenu: [
        { role: "about" },
        { type: "separator" },
        actionItem("settings"),
        { type: "separator" },
        { role: "services" },
        { type: "separator" },
        { role: "hide" },
        { role: "hideOthers" },
        { role: "unhide" },
        { type: "separator" },
        { role: "quit" },
      ],
    });
  }

  template.push(
    {
      label: "File",
      submenu: [
        actionItem("newSession"),
        actionItem("openProject"),
        actionItem("saveFile"),
        { type: "separator" },
        ...(mac
          ? []
          : [actionItem("settings"), { type: "separator" as const }]),
        { role: "close" },
        ...(mac ? [] : [{ role: "quit" as const }]),
      ],
    },
    { role: "editMenu" },
    {
      role: "viewMenu",
      submenu: [
        actionItem("commandCenter"),
        actionItem("toggleSidebar"),
        actionItem("toggleWorkspace"),
        actionItem("openWorkbench"),
        actionItem("openMonitor"),
        { type: "separator" },
        { role: "resetZoom" },
        { role: "zoomIn" },
        { role: "zoomOut" },
        { type: "separator" },
        { role: "togglefullscreen" },
        ...(development
          ? ([
              { type: "separator" },
              { role: "reload" },
              { role: "forceReload" },
              { role: "toggleDevTools" },
            ] satisfies MenuItemConstructorOptions[])
          : []),
      ],
    },
    { role: "windowMenu" },
    {
      role: "help",
      submenu: [
        {
          id: "github-repository",
          label: "GitHub repository",
          click: () => {
            openExternal("https://github.com/hangtiancheng/yukino-code");
          },
        },
      ],
    },
  );
  return Menu.buildFromTemplate(template);
}

export function registerApplicationMenu(
  window: BrowserWindow,
  menu: Electron.Menu,
): void {
  const { webContents } = window;
  const items = applicationActionIds.map(
    (action) => [action, menu.getMenuItemById(action)!] as const,
  );
  webContents.ipc.on(
    "application:availability",
    (event, availability: unknown) => {
      if (
        event.senderFrame !== webContents.mainFrame ||
        typeof availability !== "object" ||
        availability === null
      ) {
        return;
      }
      for (const [action, item] of items) {
        item.enabled =
          (availability as Record<string, unknown>)[action] === true;
      }
    },
  );
  webContents.ipc.on("application:menu", (event, x: unknown, y: unknown) => {
    if (
      event.senderFrame !== webContents.mainFrame ||
      typeof x !== "number" ||
      !Number.isFinite(x) ||
      x < 0 ||
      typeof y !== "number" ||
      !Number.isFinite(y) ||
      y < 0
    ) {
      return;
    }
    const zoom = webContents.getZoomFactor();
    const popupX = Math.round(x * zoom);
    const popupY = Math.round(y * zoom);
    const [width, height] = window.getContentSize();
    if (popupX <= width && popupY <= height) {
      menu.popup({ window, x: popupX, y: popupY });
    }
  });
  window.once("closed", () => {
    for (const [, item] of items) {
      item.enabled = false;
    }
  });
}
