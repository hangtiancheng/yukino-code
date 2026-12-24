import {
  applicationActionIds,
  applicationActions,
  type ApplicationAction,
} from "@shared/application-actions";
import { i18n } from "@shared/i18n";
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
    const { key } = applicationActions[action];
    return {
      id: action,
      label: i18n.t(`actions.${action}`),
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
        { role: "about", label: i18n.t("menu.about") },
        { type: "separator" },
        actionItem("settings"),
        { type: "separator" },
        { role: "services", label: i18n.t("menu.services") },
        { type: "separator" },
        { role: "hide", label: i18n.t("menu.hide") },
        { role: "hideOthers", label: i18n.t("menu.hideOthers") },
        { role: "unhide", label: i18n.t("menu.unhide") },
        { type: "separator" },
        { role: "quit", label: i18n.t("menu.quit") },
      ],
    });
  }

  template.push(
    {
      label: i18n.t("menu.file"),
      submenu: [
        actionItem("newSession"),
        actionItem("openProject"),
        actionItem("saveFile"),
        { type: "separator" },
        ...(mac
          ? []
          : [actionItem("settings"), { type: "separator" as const }]),
        { role: "close", label: i18n.t("menu.close") },
        ...(mac ? [] : [{ role: "quit" as const, label: i18n.t("menu.quit") }]),
      ],
    },
    {
      role: "editMenu",
      label: i18n.t("menu.edit"),
      submenu: mac
        ? undefined
        : [
            { role: "undo", label: i18n.t("editor.undo") },
            { role: "redo", label: i18n.t("editor.redo") },
            { type: "separator" },
            { role: "cut", label: i18n.t("menu.cut") },
            { role: "copy", label: i18n.t("menu.copy") },
            { role: "paste", label: i18n.t("menu.paste") },
            { role: "delete", label: i18n.t("menu.delete") },
            { type: "separator" },
            { role: "selectAll", label: i18n.t("editor.selectAll") },
          ],
    },
    {
      role: "viewMenu",
      label: i18n.t("menu.view"),
      submenu: [
        actionItem("commandCenter"),
        actionItem("toggleSidebar"),
        actionItem("toggleWorkspace"),
        actionItem("openWorkbench"),
        actionItem("openMonitor"),
        { type: "separator" },
        { role: "resetZoom", label: i18n.t("menu.resetZoom") },
        { role: "zoomIn", label: i18n.t("menu.zoomIn") },
        { role: "zoomOut", label: i18n.t("menu.zoomOut") },
        { type: "separator" },
        { role: "togglefullscreen", label: i18n.t("menu.togglefullscreen") },
        ...(development
          ? ([
              { type: "separator" },
              { role: "reload", label: i18n.t("menu.reload") },
              { role: "forceReload", label: i18n.t("menu.forceReload") },
              { role: "toggleDevTools", label: i18n.t("menu.toggleDevTools") },
            ] satisfies MenuItemConstructorOptions[])
          : []),
      ],
    },
    {
      role: "windowMenu",
      label: i18n.t("menu.window"),
      submenu: mac
        ? undefined
        : [
            { role: "minimize", label: i18n.t("menu.minimize") },
            { role: "zoom", label: i18n.t("menu.zoom") },
            { role: "close", label: i18n.t("menu.close") },
          ],
    },
    {
      role: "help",
      label: i18n.t("menu.help"),
      submenu: [
        {
          id: "github-repository",
          label: i18n.t("menu.github"),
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
  Menu.setApplicationMenu(menu);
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
      for (const action of applicationActionIds) {
        menu.getMenuItemById(action)!.enabled =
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
    for (const action of applicationActionIds) {
      menu.getMenuItemById(action)!.enabled = false;
    }
  });
}
