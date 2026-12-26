import { join } from "path";

import { createAppLogger, redactLogText } from "@main/logger";
import { installWindows } from "@main/windows";
import type { YukinoBridge } from "@main/yukino-bridge";
import { getApplicationShortcut } from "@shared/application-actions";
import type { WindowMode, WindowUnloadAction } from "@shared/ipc-types";
import { monitorArgument } from "@shared/monitor";
import {
  app,
  type Rectangle,
  screen,
  shell,
  BrowserWindow,
  nativeTheme,
} from "electron";

declare const MAIN_WINDOW_VITE_DEV_SERVER_URL: string | undefined;

if (!app.requestSingleInstanceLock()) {
  app.exit(0);
}

const isDevelopment = !app.isPackaged;
const resourcesDirectory = app.isPackaged
  ? process.resourcesPath
  : join(__dirname, "../../resources");
const appIcon = join(resourcesDirectory, "icon.png");
const logDirectory = join(app.getPath("userData"), "logs");
const logging = createAppLogger({
  directory: logDirectory,
  version: app.getVersion(),
  level: process.env.YUKINO_LOG_LEVEL,
  console: isDevelopment,
});
if (logging.filePath) {
  app.setAppLogsPath(logDirectory);
}
const log = logging.logger.child({ component: "main" });
let bridge: Promise<YukinoBridge> | undefined;
let shuttingDown = false;

function registerDockIcon(): void {
  const { dock } = app;
  if (!dock) {
    return;
  }
  const updateIcon = (): void => {
    const icon = nativeTheme.shouldUseDarkColors
      ? "dock-dark.png"
      : "dock-light.png";
    dock.setIcon(join(resourcesDirectory, icon));
  };
  updateIcon();
  nativeTheme.on("updated", updateIcon);
}

function openExternal(url: string): void {
  void shell.openExternal(url).catch((err: unknown) => {
    log.warn({ err }, "Could not open an external link");
  });
}

log.info(
  { logFile: logging.filePath, electron: process.versions.electron },
  "Application starting",
);
process.on("uncaughtExceptionMonitor", (err, origin) => {
  log.fatal({ err, origin }, "Uncaught main process exception");
  logging.flush();
});
process.on("unhandledRejection", (err: unknown) => {
  log.fatal({ err }, "Unhandled main process rejection");
  logging.flush();
  app.exit(1);
});
process.on("exit", () => {
  logging.flush();
});
app.on("child-process-gone", (_event, details) => {
  if (details.reason !== "clean-exit") {
    log.error(
      {
        processType: details.type,
        reason: details.reason,
        exitCode: details.exitCode,
      },
      "Child process exited unexpectedly",
    );
  }
});

function registerWindowControls(window: BrowserWindow): void {
  const { webContents } = window;
  let normalBounds: Rectangle | undefined;
  // macOS frameless windows ignore maximize()/unmaximize(); track zoom by bounds.
  const matchesWorkArea = (): boolean => {
    const bounds = window.getBounds();
    const area = screen.getDisplayMatching(bounds).workArea;
    return (
      Math.abs(bounds.x - area.x) <= 1 &&
      Math.abs(bounds.y - area.y) <= 1 &&
      Math.abs(bounds.width - area.width) <= 1 &&
      Math.abs(bounds.height - area.height) <= 1
    );
  };
  const isMaximized = (): boolean =>
    window.isMaximized() ||
    (process.platform === "darwin" && matchesWorkArea());
  const sendMode = (): void => {
    const mode: WindowMode = window.isFullScreen()
      ? "fullscreen"
      : isMaximized()
        ? "maximized"
        : "normal";
    webContents.send("window:mode", mode);
  };
  window.on("maximize", sendMode);
  window.on("unmaximize", sendMode);
  window.on("enter-full-screen", sendMode);
  window.on("leave-full-screen", sendMode);
  window.on("resize", sendMode);
  window.on("move", sendMode);

  webContents.ipc.on("window:control", (event, action: unknown) => {
    if (event.senderFrame !== webContents.mainFrame) {
      return;
    }
    switch (action) {
      case "get-mode":
        sendMode();
        break;
      case "minimize":
        window.minimize();
        break;
      case "toggle-maximize":
        if (window.isFullScreen()) {
          window.setFullScreen(false);
        } else if (isMaximized()) {
          if (normalBounds) {
            window.setBounds(normalBounds);
          } else {
            window.unmaximize();
          }
        } else {
          normalBounds = window.getBounds();
          if (process.platform === "darwin") {
            window.setBounds(screen.getDisplayMatching(normalBounds).workArea);
          } else {
            window.maximize();
          }
        }
        break;
      case "close":
        window.close();
        break;
    }
  });
}

function registerWindowUnloadConfirmation(window: BrowserWindow): void {
  const { webContents } = window;
  let closeAction: "close" | "quit" | null = null;
  let pending: WindowUnloadAction | null = null;
  let confirmed: WindowUnloadAction | null = null;

  const markQuit = (): void => {
    closeAction = "quit";
  };
  app.on("before-quit", markQuit);
  window.once("closed", () => {
    app.removeListener("before-quit", markQuit);
  });
  window.on("close", () => {
    closeAction ??= "close";
  });
  webContents.on("did-navigate", () => {
    pending = null;
    confirmed = null;
    closeAction = null;
  });
  webContents.on("will-prevent-unload", (event) => {
    const action = closeAction ?? "reload";
    closeAction = null;
    if (confirmed === action) {
      confirmed = null;
      // Prevent Electron from honoring the renderer's unload veto.
      event.preventDefault();
    } else {
      pending = action;
      webContents.send("window:unload-request", action);
    }
  });
  webContents.ipc.on(
    "window:unload-response",
    (event, action: unknown, discard: unknown) => {
      const request = pending;
      if (
        event.senderFrame !== webContents.mainFrame ||
        request === null ||
        request !== action ||
        typeof discard !== "boolean"
      ) {
        return;
      }
      pending = null;
      if (!discard) {
        return;
      }
      confirmed = request;
      switch (request) {
        case "close":
          window.close();
          break;
        case "quit":
          app.quit();
          break;
        case "reload":
          window.reload();
          break;
      }
    },
  );
}

function createWindow(monitor?: Rectangle): BrowserWindow {
  const mainWindow = new BrowserWindow({
    ...(monitor
      ? {
          ...monitor,
          alwaysOnTop: true,
          resizable: false,
          fullscreenable: false,
          maximizable: false,
        }
      : { width: 1480, height: 920, minWidth: 880, minHeight: 540 }),
    show: false,
    autoHideMenuBar: true,
    frame: false,
    backgroundColor: nativeTheme.shouldUseDarkColors ? "#1e1e2e" : "#eff1f5",
    icon: appIcon,
    webPreferences: {
      ...(monitor
        ? {
            additionalArguments: [monitorArgument],
            partition: "yukino-monitor",
          }
        : {}),
      preload: join(__dirname, "../preload/index.cjs"),
      contextIsolation: true,
      sandbox: true,
    },
  });

  if (!monitor) {
    registerWindowControls(mainWindow);
    registerWindowUnloadConfirmation(mainWindow);
  }
  const { webContents } = mainWindow;
  webContents.on("before-input-event", (event, input) => {
    // Let the renderer route workspace shortcuts according to focus and modal state.
    webContents.setIgnoreMenuShortcuts(
      !monitor &&
        Boolean(
          getApplicationShortcut(
            input.key,
            input,
            process.platform === "darwin",
          ),
        ),
    );
    if (input.type !== "keyDown") {
      return;
    }

    if (isDevelopment && input.code === "F12") {
      event.preventDefault();
      if (input.isAutoRepeat) {
        return;
      }
      if (webContents.isDevToolsOpened()) {
        webContents.closeDevTools();
      } else {
        webContents.openDevTools({ mode: "undocked" });
      }
    }
  });

  mainWindow.once("ready-to-show", () => {
    log.info({ windowId: mainWindow.id }, "Window ready");
    mainWindow.show();
  });
  const rendererLog = logging.logger.child({
    component: "renderer",
    windowId: mainWindow.id,
    role: monitor ? "monitor" : "workspace",
  });
  mainWindow.webContents.on("console-message", (details) => {
    if (details.level === "error" || details.level === "warning") {
      rendererLog[details.level === "error" ? "error" : "warn"](
        {
          err: new Error(details.message),
          source: redactLogText(details.sourceId),
          line: details.lineNumber,
        },
        "Renderer console message",
      );
    }
  });
  mainWindow.webContents.on("preload-error", (_event, path, err) => {
    rendererLog.error({ err, path }, "Preload failed");
  });
  mainWindow.webContents.on("render-process-gone", (_event, details) => {
    if (details.reason !== "clean-exit") {
      rendererLog.error(
        { reason: details.reason, exitCode: details.exitCode },
        "Renderer exited unexpectedly",
      );
    }
  });
  mainWindow.webContents.on("unresponsive", () => {
    rendererLog.warn("Renderer is unresponsive");
  });
  mainWindow.webContents.on(
    "did-fail-load",
    (_event, code, description, _url, isMainFrame) => {
      if (isMainFrame && code !== -3) {
        rendererLog.error({ code, description }, "Renderer failed to load");
      }
    },
  );

  webContents.on("will-navigate", (event) => {
    if (event.url !== webContents.getURL()) {
      event.preventDefault();
    }
  });
  webContents.setWindowOpenHandler((details) => {
    if (/^https?:\/\//u.test(details.url)) {
      openExternal(details.url);
    }
    return { action: "deny" };
  });

  const load = MAIN_WINDOW_VITE_DEV_SERVER_URL
    ? mainWindow.loadURL(MAIN_WINDOW_VITE_DEV_SERVER_URL)
    : mainWindow.loadFile(join(__dirname, "../renderer/index.html"));
  void load.catch((err: unknown) => {
    if (!mainWindow.isDestroyed()) {
      rendererLog.error({ err }, "Could not load the renderer");
      mainWindow.destroy();
    }
  });
  return mainWindow;
}

let showWorkspace: (() => void) | undefined;
const activate = (): void => {
  if (!shuttingDown) {
    showWorkspace?.();
  }
};
app.on("second-instance", activate);
app.on("activate", activate);
void app
  .whenReady()
  .then(() => {
    log.info("Application ready");
    registerDockIcon();
    if (process.platform === "win32") {
      app.setAppUserModelId(
        isDevelopment ? process.execPath : "com.yukino.app",
      );
    }

    bridge = import("@main/yukino-bridge").then(({ YukinoBridge }) => {
      const instance = new YukinoBridge(logging.logger);
      instance.applyTheme();
      return instance;
    });

    showWorkspace = installWindows(
      createWindow,
      bridge,
      isDevelopment,
      openExternal,
    );
    showWorkspace();
    return bridge;
  })
  .catch((err: unknown) => {
    log.fatal({ err }, "Application startup failed");
    logging.flush();
    app.exit(1);
  });

app.on("window-all-closed", () => {
  if (process.platform !== "darwin") {
    app.quit();
  }
});

app.on("will-quit", (event) => {
  event.preventDefault();
  if (shuttingDown) {
    return;
  }
  shuttingDown = true;
  log.info("Application stopping");
  void Promise.resolve(bridge)
    .then((instance) => instance?.dispose())
    .catch((err: unknown) => {
      log.error({ err }, "Agent cleanup failed");
    })
    .then(async () => {
      log.info("Application stopped");
      await logging.close();
    })
    .catch((err: unknown) => {
      console.error(
        `Could not close application logs: ${redactLogText(String(err))}`,
      );
    })
    .finally(() => {
      setImmediate(() => {
        app.exit(0);
      });
    });
});
