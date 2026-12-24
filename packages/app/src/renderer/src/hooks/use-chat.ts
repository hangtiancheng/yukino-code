// Owns the chat reducer, the bridge event subscription, and every action the
// UI can trigger. Components stay presentational.

import { subscribeBridgeEvents } from "@renderer/lib/bridge-events";
import {
  chatReducer,
  initialChatState,
  type ChatState,
} from "@renderer/lib/chat-state";
import { applyTheme } from "@renderer/lib/theme";
import { i18n } from "@shared/i18n";
import type {
  BridgeEvent,
  MessageDelivery,
  PermissionResponse,
  SessionSummary,
} from "@shared/ipc-types";
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useReducer,
  useRef,
  useState,
  startTransition,
} from "react";
import { toast } from "sonner";

export interface UseChat {
  state: ChatState;
  send: (text: string, delivery?: MessageDelivery) => Promise<boolean>;
  abort: () => void;
  startNewSession: () => void;
  resumeSession: (sessionId: string, cwd?: string) => void;
  chooseFolder: () => void;
  respondPermission: (id: string, response: PermissionResponse) => void;
  respondAsk: (id: string, answers: Record<string, string>) => void;
  themeMode: "system" | "light" | "dark";
  setThemeMode: (mode: "system" | "light" | "dark") => void;
  isDark: boolean;
  retry: () => void;
}

const reportError = (error: unknown): void => {
  toast.error(error instanceof Error ? error.message : String(error));
};

export function useChat(): UseChat {
  const [state, dispatch] = useReducer(chatReducer, initialChatState);
  const [themeMode, setThemeModeState] = useState<"system" | "light" | "dark">(
    () => {
      const mode = document.documentElement.dataset.themeMode;
      return mode === "light" || mode === "dark" ? mode : "system";
    },
  );
  const [isDark, setIsDark] = useState(() =>
    document.documentElement.classList.contains("dark"),
  );
  const themeRequest = useRef(0);
  const initStarted = useRef(false);
  const navigating = useRef(false);

  const applyEvent = useCallback((event: BridgeEvent) => {
    dispatch({ type: "event", event });
    if (event.type === "preferences") {
      themeRequest.current++;
      setThemeModeState(
        event.data.values.theme === "auto" ? "system" : event.data.values.theme,
      );
      setIsDark(
        event.data.values.theme === "dark" ||
          (event.data.values.theme === "auto" &&
            window.matchMedia("(prefers-color-scheme: dark)").matches),
      );
    }
  }, []);

  // Subscribe to the bridge event stream and native theme changes.
  useEffect(() => {
    let frame: number | undefined;
    let pending: BridgeEvent[] = [];
    let sessionTimer: ReturnType<typeof setTimeout> | undefined;
    let readingSessions = false;
    let sessionsChanged = false;
    let disposed = false;
    const refreshSessions = (): void => {
      sessionsChanged = true;
      if (readingSessions || sessionTimer !== undefined || disposed) {
        return;
      }
      sessionTimer = setTimeout(() => {
        sessionTimer = undefined;
        sessionsChanged = false;
        readingSessions = true;
        void window.electronApi
          .listSessions()
          .then((sessions: SessionSummary[]) => {
            if (!disposed) {
              startTransition(() => {
                dispatch({ type: "set_sessions", sessions });
              });
            }
          })
          .catch((error: unknown) => {
            if (!disposed) {
              dispatch({ type: "set_sessions", sessions: null });
              reportError(error);
            }
          })
          .finally(() => {
            readingSessions = false;
            if (sessionsChanged) {
              refreshSessions();
            }
          });
      }, 100);
    };
    let loadedSessions = false;
    const flush = (): void => {
      if (frame !== undefined) {
        cancelAnimationFrame(frame);
        frame = undefined;
      }
      const events = pending;
      pending = [];
      for (const event of events) {
        applyEvent(event);
      }
    };
    const offEvent = subscribeBridgeEvents((event) => {
      switch (event.type) {
        case "sessions_changed":
          refreshSessions();
          return;
        case "open_settings":
        case "open_runtime":
        case "runtime_changed":
        case "workspace_changed":
        case "plan_approval":
          return;
      }
      if (event.type === "stream_text" || event.type === "thinking_text") {
        const last = pending.at(-1);
        if (last?.type === event.type) {
          last.data.text += event.data.text;
        } else {
          pending.push({ ...event, data: { ...event.data } });
        }
        frame ??= requestAnimationFrame(flush);
      } else {
        flush();
        applyEvent(event);
        if (
          (!loadedSessions && event.type === "init_state") ||
          event.type === "session_changed" ||
          (event.type === "run_state" && !event.data.streaming)
        ) {
          loadedSessions = true;
          refreshSessions();
        }
      }
    });
    const offTheme = window.electronApi.onTheme((theme) => {
      setIsDark(theme === "dark");
    });
    return () => {
      disposed = true;
      clearTimeout(sessionTimer);
      offEvent();
      offTheme();
      if (frame !== undefined) {
        cancelAnimationFrame(frame);
      }
    };
  }, [applyEvent]);

  const initialize = useCallback(() => {
    void window.electronApi.init().catch((error: unknown) => {
      applyEvent({
        type: "init_state",
        data: {
          ok: false,
          error: error instanceof Error ? error.message : String(error),
        },
      });
    });
  }, [applyEvent]);

  useEffect(() => {
    if (initStarted.current) {
      return;
    }
    initStarted.current = true;
    initialize();
    const request = themeRequest.current;
    void window.electronApi
      .getTheme()
      .then((theme) => {
        if (request === themeRequest.current) {
          setThemeModeState(theme.mode);
          setIsDark(theme.dark);
        }
      })
      .catch(reportError);
  }, [initialize]);

  const retry = useCallback(() => {
    dispatch({ type: "set_initializing", value: true });
    initialize();
  }, [initialize]);

  // Reflect the .dark class for the shadcn custom dark variant.
  useLayoutEffect(() => {
    applyTheme(isDark);
    document.documentElement.dataset.themeMode = themeMode;
  }, [isDark, themeMode]);

  const send = useCallback(
    async (text: string, delivery: MessageDelivery = "steer") => {
      const trimmed = text.trim();
      if (!trimmed || navigating.current) {
        return false;
      }
      // Foreground IPC lasts through the turn. Queued sends resolve on acceptance.
      const inputId = crypto.randomUUID();
      const accepted = Promise.withResolvers<boolean>();
      const off = subscribeBridgeEvents((event) => {
        if (event.type === "user_input" && event.data.id === inputId) {
          accepted.resolve(true);
        }
      });
      try {
        void window.electronApi.send(trimmed, delivery, inputId).then(
          () => {
            accepted.resolve(true);
          },
          (error: unknown) => {
            reportError(error);
            accepted.resolve(false);
          },
        );
        return await accepted.promise;
      } finally {
        off();
      }
    },
    [],
  );

  const abort = useCallback(() => {
    void window.electronApi.abort().catch(reportError);
  }, []);

  const navigate = useCallback((operation: () => Promise<unknown>) => {
    if (navigating.current) {
      return;
    }
    navigating.current = true;
    dispatch({ type: "set_initializing", value: true });
    void operation()
      .catch(reportError)
      .finally(() => {
        navigating.current = false;
        dispatch({ type: "set_initializing", value: false });
      });
  }, []);

  const startNewSession = useCallback(() => {
    navigate(() => window.electronApi.newSession());
  }, [navigate]);

  const resumeSession = useCallback(
    (sessionId: string, cwd?: string) => {
      navigate(async () => {
        const result = await window.electronApi.resumeSession(sessionId, cwd);
        if (result.switchedCwd) {
          toast.success(i18n.t("app.switched"));
        }
      });
    },
    [navigate],
  );

  const chooseFolder = useCallback(() => {
    navigate(async () => {
      const result = await window.electronApi.selectFolder();
      if (result.cwd) {
        dispatch({ type: "clear_items" });
      }
    });
  }, [navigate]);

  const respondPermission = useCallback(
    (id: string, response: PermissionResponse) => {
      void window.electronApi
        .respondPermission(id, response)
        .catch(reportError);
    },
    [],
  );

  const respondAsk = useCallback(
    (id: string, answers: Record<string, string>) => {
      void window.electronApi.respondAsk(id, answers).catch(reportError);
    },
    [],
  );

  const setThemeMode = useCallback((mode: "system" | "light" | "dark") => {
    const request = ++themeRequest.current;
    void window.electronApi
      .setTheme(mode)
      .then(() => window.electronApi.getTheme())
      .then((theme) => {
        if (request === themeRequest.current) {
          setThemeModeState(theme.mode);
          setIsDark(theme.dark);
        }
      })
      .catch(reportError);
  }, []);

  // Track OS theme flips while in system mode.
  useEffect(() => {
    if (themeMode !== "system") {
      return;
    }
    const media = window.matchMedia("(prefers-color-scheme: dark)");
    const onChange = (event: MediaQueryListEvent): void => {
      setIsDark(event.matches);
    };
    media.addEventListener("change", onChange);
    return () => {
      media.removeEventListener("change", onChange);
    };
  }, [themeMode]);

  return {
    state,
    send,
    abort,
    startNewSession,
    resumeSession,
    chooseFolder,
    respondPermission,
    respondAsk,
    themeMode,
    setThemeMode,
    isDark,
    retry,
  };
}
