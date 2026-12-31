import { ChatArea } from "@renderer/components/chat/chat-area";
import { ChatItemRow } from "@renderer/components/chat/chat-item";
import { Composer } from "@renderer/components/chat/composer";
import { Header } from "@renderer/components/chat/header";
import { MessageQueue } from "@renderer/components/chat/message-queue";
import { PlanDialog } from "@renderer/components/chat/plan-dialog";
import { RuntimeStatus } from "@renderer/components/chat/runtime-status";
import { Sidebar } from "@renderer/components/chat/sidebar";
import { Button } from "@renderer/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@renderer/components/ui/dialog";
import { ErrorDetails } from "@renderer/components/ui/error-details";
import { Spinner } from "@renderer/components/ui/spinner";
import { Toaster } from "@renderer/components/ui/toaster";
import { TooltipProvider } from "@renderer/components/ui/tooltip";
import type {
  EditorPanelHandle,
  EditorPanelStatus,
} from "@renderer/components/workspace/editor-panel";
import { useChat } from "@renderer/hooks/use-chat";
import { useRuntime } from "@renderer/hooks/use-runtime";
import { isMac } from "@renderer/lib/application-shortcuts";
import { subscribeBridgeEvents } from "@renderer/lib/bridge-events";
import { McpAppContext } from "@renderer/lib/mcp/context";
import {
  PreferencesContext,
  DEFAULT_PREFERENCES,
} from "@renderer/lib/preferences";
import { folderName } from "@renderer/lib/utils";
import {
  getApplicationShortcut,
  type ApplicationAction,
  type ApplicationActionAvailability,
} from "@shared/application-actions";
import type { BridgeEvent, WindowUnloadAction } from "@shared/ipc-types";
import type { WorkbenchPage } from "@shared/workspace-types";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import {
  AlertTriangleIcon,
  ArrowRightIcon,
  FolderOpenIcon,
  SnowflakeIcon,
  TargetIcon,
  ListChecksIcon,
} from "lucide-react";
import {
  lazy,
  Suspense,
  useCallback,
  useEffect,
  useEffectEvent,
  useMemo,
  useRef,
  useState,
} from "react";
import { useTranslation } from "react-i18next";
import {
  Group,
  Panel,
  Separator,
  type GroupImperativeHandle,
} from "react-resizable-panels";
import { toast } from "sonner";

const CommandPalette = lazy(() =>
  import("@renderer/components/chat/command-palette").then((module) => ({
    default: module.CommandPalette,
  })),
);
const RuntimeDialog = lazy(() =>
  import("@renderer/components/chat/runtime-dialog").then((module) => ({
    default: module.RuntimeDialog,
  })),
);
const SettingsDialog = lazy(() =>
  import("@renderer/components/chat/settings-dialog").then((module) => ({
    default: module.SettingsDialog,
  })),
);
const EditorPanel = lazy(() =>
  import("@renderer/components/workspace/editor-panel").then((module) => ({
    default: module.EditorPanel,
  })),
);
const report = (error: unknown): void => {
  toast.error(error instanceof Error ? error.message : String(error));
};

type PendingAction =
  { type: "switch-project"; run: () => void } | { type: WindowUnloadAction };

const unsavedPrompts = {
  "switch-project": {
    description: "unsaved.switchProject",
    cancel: "unsaved.keepEditing",
    confirm: "unsaved.switchAnyway",
  },
  close: {
    description: "unsaved.closeWindow",
    cancel: "unsaved.returnToSave",
    confirm: "unsaved.discardClose",
  },
  quit: {
    description: "unsaved.quit",
    cancel: "unsaved.returnToSave",
    confirm: "unsaved.discardQuit",
  },
  reload: {
    description: "unsaved.reload",
    cancel: "unsaved.returnToSave",
    confirm: "unsaved.discardReload",
  },
} as const satisfies Record<
  PendingAction["type"],
  { description: string; cancel: string; confirm: string }
>;

function App(): React.JSX.Element {
  const { t } = useTranslation();
  const chat = useChat();
  const { state } = chat;
  const init = state.init;
  const cwd = init?.cwd ?? null;
  const queryClient = useQueryClient();
  const { data: workspace } = useQuery({
    queryKey: ["workspace-info", cwd],
    queryFn: () => window.electronApi.workspaceInfo(),
    enabled: cwd !== null,
  });
  const workspaceMode =
    workspace?.cwd === cwd ? (workspace.isGitRepo ? "git" : "files") : null;
  const failed = init !== null && !init.ok;
  const booting = state.initializing && init === null;
  const [sidebarOpen, setSidebarOpen] = useState(
    () => window.innerWidth > 1150,
  );
  const [openGitByDefault] = useState(() => window.innerWidth >= 1200);
  const [showEditor, setEditorOpen] = useState<boolean | null>(null);
  const editorOpen =
    workspaceMode !== null &&
    (showEditor ?? (workspaceMode === "git" && openGitByDefault));
  const [editorExpanded, setEditorExpanded] = useState(false);
  const [compact, setCompact] = useState(() => window.innerWidth < 720);
  const fullEditor = editorOpen && (editorExpanded || compact);
  const [settingsOpen, setSettingsOpen] = useState(false);
  const [runtimeOpen, setRuntimeOpen] = useState(false);
  const [runtimePage, setRuntimePage] = useState<WorkbenchPage>("overview");
  const [commandsOpen, setCommandsOpen] = useState(false);
  const [plan, setPlan] =
    useState<Extract<BridgeEvent, { type: "plan_approval" }>["data"]>(null);
  const [composerDraft, setComposerDraft] = useState<{
    text: string;
    id: number;
    sessionId: string | null;
    append: boolean;
  } | null>(null);
  const draft = useCallback(
    (text: string, append = false): void => {
      setComposerDraft((current) => ({
        text,
        id: (current?.id ?? 0) + 1,
        sessionId: state.activeSessionId,
        append,
      }));
    },
    [state.activeSessionId],
  );
  const runtime = useRuntime(
    init?.ok ? state.activeSessionId : null,
    state.streaming,
    runtimeOpen,
  );
  const overview = runtime.overview;
  const savedTitle = useMemo(
    () =>
      state.sessions?.find((session) => session.id === state.activeSessionId)
        ?.firstMessage,
    [state.sessions, state.activeSessionId],
  );
  const sessionTitle =
    savedTitle ||
    state.items.find((item) => item.kind === "user")?.text ||
    t("actions.newSession");
  const openRuntime = useCallback((page: WorkbenchPage = "overview"): void => {
    setRuntimePage(page);
    setRuntimeOpen(true);
  }, []);
  const editor = useRef<EditorPanelHandle>(null);
  const [editorStatus, setEditorStatus] = useState<
    (EditorPanelStatus & { cwd: string | null }) | null
  >(null);
  const dirty = editorStatus?.cwd === cwd && editorStatus.dirty;
  const canSave =
    editorOpen && editorStatus?.cwd === cwd && editorStatus.canSave;
  const closeFilePromptOpen =
    workspaceMode !== null &&
    editorStatus?.cwd === cwd &&
    editorStatus.closePromptOpen;
  const updateEditorStatus = useCallback(
    (status: EditorPanelStatus) => {
      setEditorStatus({ ...status, cwd });
    },
    [cwd],
  );
  const [pendingAction, setPendingAction] = useState<PendingAction | null>(
    null,
  );
  const unsavedPrompt = pendingAction
    ? unsavedPrompts[pendingAction.type]
    : null;
  const resolvePendingAction = (confirmed: boolean): void => {
    if (pendingAction?.type === "switch-project") {
      if (confirmed) {
        pendingAction.run();
      }
    } else if (pendingAction) {
      window.electronApi.respondToWindowUnload(pendingAction.type, confirmed);
    }
    setPendingAction(null);
  };
  const group = useRef<GroupImperativeHandle>(null);
  const splitSize = useRef(48);
  const hasItems = state.items.length > 0;
  const approvalObscured =
    booting ||
    failed ||
    runtimeOpen ||
    settingsOpen ||
    commandsOpen ||
    fullEditor;
  const pending = state.approvals;
  const sessionStatus =
    pending.length || plan
      ? "awaiting"
      : state.streaming
        ? "working"
        : state.initializing
          ? "opening"
          : failed
            ? "disconnected"
            : "ready";
  const model = init?.ok ? init.model : "";
  useEffect(() => {
    window.electronApi.publishMonitor({
      project: cwd ? folderName(cwd) : "Yukino",
      model,
      status: sessionStatus,
      queued: state.queue.length,
      dark: chat.isDark,
    });
  }, [cwd, model, sessionStatus, state.queue.length, chat.isDark]);
  useEffect(() => window.electronApi.onMonitorStop(chat.abort), [chat.abort]);
  const approvalOpen =
    (approvalObscured && pending.length > 0) ||
    pending.some(
      (item) => item.kind === "ask" && item.payload.purpose === "project_trust",
    );
  const guard = useCallback(
    (action: () => void): void => {
      if (dirty) {
        setPendingAction({ type: "switch-project", run: action });
      } else {
        action();
      }
    },
    [dirty],
  );
  const chooseFolder = useCallback(() => {
    guard(chat.chooseFolder);
  }, [guard, chat.chooseFolder]);
  const resumeSession = useCallback(
    (id: string, path?: string) => {
      if (id === state.activeSessionId && (!path || path === cwd)) {
        return;
      }
      guard(() => {
        chat.resumeSession(id, path);
        if (window.innerWidth <= 1000) {
          setSidebarOpen(false);
        }
      });
    },
    [guard, chat.resumeSession, state.activeSessionId, cwd],
  );
  const closeSidebar = useCallback(() => {
    setSidebarOpen(false);
  }, []);
  const toggleSidebar = useCallback(() => {
    setSidebarOpen((open) => !open);
  }, []);
  const openWorkspace = useCallback(() => {
    if (workspaceMode) {
      setEditorOpen(!editorOpen);
    }
  }, [editorOpen, workspaceMode]);
  const closeEditor = useCallback(() => {
    setEditorOpen(false);
  }, []);
  const expandEditor = useCallback(() => {
    setEditorExpanded((expanded) => !expanded);
  }, []);
  const openSettings = useCallback(() => {
    setSettingsOpen(true);
  }, []);
  const openCommands = useCallback(() => {
    setCommandsOpen(true);
  }, []);
  const setPermissionMode = useCallback(
    (mode: Parameters<typeof window.electronApi.setPermissionMode>[0]) => {
      void window.electronApi.setPermissionMode(mode).catch(report);
    },
    [],
  );
  const recall = useCallback(
    (text: string) => {
      draft(text, true);
    },
    [draft],
  );

  const busy = state.streaming || state.initializing;
  const connected = init?.ok === true;
  const modalOpen =
    pendingAction !== null ||
    settingsOpen ||
    runtimeOpen ||
    closeFilePromptOpen ||
    approvalOpen ||
    plan !== null;
  const actionAvailability = useMemo<ApplicationActionAvailability>(
    () => ({
      commandCenter: !modalOpen,
      newSession: !modalOpen && connected && !busy,
      openProject: !modalOpen && !busy,
      saveFile: !modalOpen && canSave,
      toggleSidebar: !modalOpen,
      toggleWorkspace: !modalOpen && workspaceMode !== null,
      openMonitor: true,
      openWorkbench: !modalOpen && connected,
      settings: !modalOpen,
    }),
    [busy, canSave, connected, modalOpen, workspaceMode],
  );
  const runApplicationAction = (action: ApplicationAction): void => {
    if (!actionAvailability[action]) {
      return;
    }
    if (action === "commandCenter" && commandsOpen) {
      setCommandsOpen(false);
      return;
    }
    const handlers: Record<ApplicationAction, () => void> = {
      commandCenter: openCommands,
      newSession: chat.startNewSession,
      openProject: chooseFolder,
      saveFile: () => editor.current?.save(),
      toggleSidebar,
      toggleWorkspace: openWorkspace,
      openMonitor: () => {
        window.electronApi.openMonitor();
      },
      openWorkbench: openRuntime,
      settings: openSettings,
    };
    if (action !== "commandCenter") {
      setCommandsOpen(false);
    }
    handlers[action]();
  };
  const onApplicationAction = useEffectEvent(runApplicationAction);

  useEffect(() => {
    window.electronApi.setApplicationActionAvailability(actionAvailability);
  }, [actionAvailability]);

  useEffect(() => {
    const media = window.matchMedia("(width < 720px)");
    const onChange = (): void => {
      setCompact(media.matches);
    };
    media.addEventListener("change", onChange);
    return () => {
      media.removeEventListener("change", onChange);
    };
  }, []);

  useEffect(() => {
    const frame = requestAnimationFrame(() => {
      if (workspaceMode) {
        group.current?.setLayout({
          conversation: editorOpen
            ? fullEditor
              ? 0
              : 100 - splitSize.current
            : 100,
          editor: editorOpen ? (fullEditor ? 100 : splitSize.current) : 0,
        });
      }
    });
    return () => {
      cancelAnimationFrame(frame);
    };
  }, [cwd, workspaceMode, editorOpen, fullEditor]);

  useEffect(
    () =>
      subscribeBridgeEvents((event) => {
        if (event.type === "open_settings") {
          setSettingsOpen(true);
        }
        if (event.type === "open_runtime") {
          setRuntimePage(event.page ?? "overview");
          setRuntimeOpen(true);
        }
        if (event.type === "plan_approval") {
          setPlan(event.data);
        }
        if (
          (event.type === "workspace_changed" &&
            event.data.cwd === cwd &&
            !event.data.paths?.length) ||
          (event.type === "run_state" && !event.data.streaming)
        ) {
          void queryClient.invalidateQueries({
            queryKey: ["workspace-info", cwd],
          });
        }
      }),
    [cwd, queryClient],
  );
  useEffect(() => {
    if (!cwd) {
      return;
    }
    const refreshWorkspace = (): void => {
      void queryClient.invalidateQueries({ queryKey: ["workspace-info", cwd] });
    };
    window.addEventListener("focus", refreshWorkspace);
    return () => {
      window.removeEventListener("focus", refreshWorkspace);
    };
  }, [cwd, queryClient]);
  useEffect(() => {
    const handle = (event: KeyboardEvent): void => {
      if (
        event.defaultPrevented ||
        event.isComposing ||
        (event.ctrlKey &&
          event.target instanceof Element &&
          event.target.closest("[data-terminal-input]"))
      ) {
        return;
      }
      const action = getApplicationShortcut(
        event.key,
        {
          meta: event.metaKey,
          control: event.ctrlKey,
          alt: event.altKey,
          shift: event.shiftKey,
        },
        isMac,
      );
      if (!action) {
        return;
      }
      event.preventDefault();
      event.stopPropagation();
      if (!event.repeat) {
        onApplicationAction(action);
      }
    };
    const unsubscribe = window.electronApi.onApplicationAction((action) => {
      onApplicationAction(action);
    });
    window.addEventListener("keydown", handle, true);
    return () => {
      window.removeEventListener("keydown", handle, true);
      unsubscribe();
    };
  }, []);
  useEffect(() => {
    const prevent = (event: BeforeUnloadEvent): void => {
      if (dirty) {
        event.preventDefault();
      }
    };
    window.addEventListener("beforeunload", prevent);
    return () => {
      window.removeEventListener("beforeunload", prevent);
    };
  }, [dirty]);
  useEffect(
    () =>
      window.electronApi.onWindowUnloadRequest((type) => {
        setPendingAction({ type });
      }),
    [],
  );

  const sendPrompt = useCallback(
    (text: string) => {
      void chat.send(text);
    },
    [chat.send],
  );

  const mcpHost = useMemo<NonNullable<React.ContextType<typeof McpAppContext>>>(
    () => ({
      request: (appId, operation) =>
        window.electronApi.requestMcpApp(appId, operation),
      sendMessage: (text) => {
        sendPrompt(text);
        return true;
      },
      theme: chat.isDark ? "dark" : "light",
    }),
    [sendPrompt, chat.isDark],
  );

  return (
    <PreferencesContext.Provider
      value={state.preferences?.values ?? DEFAULT_PREFERENCES}
    >
      <TooltipProvider>
        <McpAppContext.Provider value={mcpHost}>
          <div className="relative flex h-full min-w-0 bg-background">
            <Sidebar
              open={sidebarOpen}
              sessions={state.sessions}
              activeSessionId={state.activeSessionId}
              currentProjectKey={init?.ok ? init.projectKey : null}
              onResumeSession={resumeSession}
              onClose={closeSidebar}
              onNewSession={chat.startNewSession}
              disabled={busy}
              canStartNewSession={actionAvailability.newSession}
            />
            {sidebarOpen ? (
              <button
                className="hidden max-[1000px]:absolute max-[1000px]:inset-0 max-[1000px]:z-35 max-[1000px]:block max-[1000px]:bg-scrim/25 max-[1000px]:backdrop-blur-[2px]"
                aria-label={t("app.closeNavigation")}
                onClick={() => {
                  setSidebarOpen(false);
                }}
              />
            ) : null}
            <div className="flex h-full min-w-0 flex-1 flex-col">
              <Header
                init={init}
                sidebarOpen={sidebarOpen}
                editorOpen={editorOpen}
                workspaceMode={workspaceMode}
                streaming={state.streaming || state.initializing}
                onToggleSidebar={toggleSidebar}
                onOpenWorkspace={openWorkspace}
                onChooseFolder={chooseFolder}
                onOpenSettings={openSettings}
                onOpenRuntime={openRuntime}
                onOpenCommands={openCommands}
                sessionTitle={sessionTitle}
                sessionStatus={sessionStatus}
              />
              <Group
                groupRef={group}
                className="relative flex min-h-0 flex-1 overflow-hidden"
                orientation="horizontal"
                onLayoutChanged={(layout, meta) => {
                  if (
                    meta.isUserInteraction &&
                    editorOpen &&
                    !fullEditor &&
                    layout.editor > 0
                  ) {
                    splitSize.current = layout.editor;
                  }
                }}
              >
                <Panel
                  id="conversation"
                  defaultSize="52%"
                  minSize={fullEditor ? "0%" : "30%"}
                  maxSize={fullEditor ? "0%" : "100%"}
                  className={`workspace-conversation flex min-h-0 min-w-0 flex-1 flex-col ${fullEditor ? "hidden" : ""}`}
                  aria-label={t("app.conversation")}
                  role="main"
                >
                  {overview?.goal || overview?.taskCount ? (
                    <div className="conversation-column shrink-0 pt-3 pb-2.5">
                      <button
                        className="workbench-tile flex w-full items-center gap-2 rounded-lg border px-3 py-2 text-left text-[11px]"
                        onClick={() => {
                          openRuntime("tasks");
                        }}
                      >
                        {overview.goal ? (
                          <TargetIcon className="size-3.5 shrink-0 text-accent-foreground" />
                        ) : (
                          <ListChecksIcon className="size-3.5 shrink-0 text-accent-foreground" />
                        )}
                        <span className="min-w-0 flex-1 truncate">
                          {overview.goal?.objective ??
                            overview.currentTask ??
                            t("common.tasks")}
                        </span>
                        {overview.taskCount ? (
                          <small className="shrink-0 text-[10px] text-muted-foreground tabular-nums">
                            {overview.completedTasks}/{overview.taskCount}
                          </small>
                        ) : overview.goal ? (
                          <RuntimeStatus status={overview.goal.status} />
                        ) : null}
                        <ArrowRightIcon className="size-3.5 shrink-0 text-accent-foreground" />
                      </button>
                    </div>
                  ) : null}
                  {failed ? (
                    <div className="flex min-h-0 flex-1 items-center justify-center p-6">
                      <div className="flex w-[min(100%,390px)] min-w-0 flex-col items-start gap-3 rounded-2xl border border-border/75 bg-surface p-5 sm:p-6">
                        <span
                          className="grid size-9 place-items-center rounded-lg bg-warning/12 text-warning"
                          aria-hidden="true"
                        >
                          <AlertTriangleIcon className="size-5" />
                        </span>
                        <h2 className="text-xl leading-tight font-semibold tracking-tight">
                          {init.kind === "project"
                            ? t("app.projectUnavailable")
                            : init.kind === "config"
                              ? t("app.configureProvider")
                              : t("app.connectionFailed")}
                        </h2>
                        <p className="max-w-full text-[13px] leading-relaxed wrap-anywhere text-muted-foreground">
                          {init.errorKey
                            ? t(`errors.${init.errorKey}`)
                            : init.error}
                        </p>
                        {init.details || init.configPath ? (
                          <ErrorDetails>
                            {init.details ?? init.configPath!}
                          </ErrorDetails>
                        ) : null}
                        <div className="flex flex-wrap gap-2">
                          {init.kind === "project" ? (
                            <Button onClick={chooseFolder}>
                              <FolderOpenIcon />
                              {t("app.chooseProject")}
                            </Button>
                          ) : (
                            <Button
                              onClick={() => {
                                setSettingsOpen(true);
                              }}
                            >
                              {init.kind === "config"
                                ? t("common.addProvider")
                                : t("app.checkSettings")}
                            </Button>
                          )}
                          <Button
                            variant="outline"
                            onClick={chat.retry}
                            disabled={state.initializing}
                          >
                            {state.initializing ? <Spinner /> : null}
                            {t("app.reconnect")}
                          </Button>
                        </div>
                      </div>
                    </div>
                  ) : booting ? (
                    <div className="flex min-h-0 flex-1 flex-col items-center justify-center gap-3 p-5 text-center text-xs">
                      <Spinner />
                      {t("app.connecting")}
                    </div>
                  ) : hasItems ? (
                    <ChatArea
                      key={`${state.activeSessionId}:${state.historyVersion}`}
                      items={state.items}
                      streaming={state.streaming}
                      activeSubagents={state.activeSubagents}
                      onRespondPermission={chat.respondPermission}
                      onRespondAsk={chat.respondAsk}
                    />
                  ) : (
                    <section
                      className="conversation-column conversation-start"
                      aria-labelledby="conversation-title"
                    >
                      <SnowflakeIcon
                        aria-hidden="true"
                        className="size-8 text-primary"
                        strokeWidth={1.5}
                      />
                      <h1
                        id="conversation-title"
                        className="text-2xl leading-tight font-semibold tracking-tight text-balance"
                      >
                        {t("app.greeting")}
                      </h1>
                    </section>
                  )}
                  {!failed && !booting ? (
                    <footer
                      className="conversation-column shrink-0 pt-2 pb-4 data-empty:mb-auto data-empty:pb-8"
                      data-empty={!hasItems || undefined}
                    >
                      <MessageQueue
                        key={`queue-${state.activeSessionId}`}
                        entries={state.queue}
                        onRecall={recall}
                      />
                      <Composer
                        key={state.activeSessionId}
                        streaming={state.streaming}
                        disabled={!init?.ok || state.initializing}
                        onSend={chat.send}
                        onAbort={chat.abort}
                        draft={
                          composerDraft?.sessionId === state.activeSessionId
                            ? composerDraft
                            : null
                        }
                        model={init?.ok ? init.model : t("common.disconnected")}
                        permissionMode={
                          init?.ok ? init.permissionMode : "default"
                        }
                        onOpenSettings={openSettings}
                        onPermissionMode={setPermissionMode}
                      />
                    </footer>
                  ) : null}
                </Panel>
                {cwd && workspaceMode ? (
                  <>
                    <Separator
                      aria-label={t("app.resizeWorkspace")}
                      className={`workspace-divider ${!editorOpen || fullEditor ? "hidden" : ""}`}
                    />
                    <Panel
                      id="editor"
                      defaultSize="48%"
                      minSize={editorOpen ? 320 : 0}
                      maxSize={editorOpen ? "100%" : "0%"}
                      className={`min-w-0 overflow-hidden ${editorOpen ? "" : "hidden"}`}
                      inert={!editorOpen}
                    >
                      {editorOpen || showEditor !== null || dirty ? (
                        <Suspense fallback={<Spinner className="m-4" />}>
                          <EditorPanel
                            ref={editor}
                            key={cwd}
                            cwd={cwd}
                            git={workspaceMode === "git"}
                            visible={editorOpen}
                            dark={chat.isDark}
                            expanded={fullEditor}
                            canExpand={!compact}
                            onExpand={expandEditor}
                            onClose={closeEditor}
                            onStatusChange={updateEditorStatus}
                          />
                        </Suspense>
                      ) : null}
                    </Panel>
                  </>
                ) : null}
              </Group>
            </div>
          </div>
          {settingsOpen ? (
            <Suspense fallback={null}>
              <SettingsDialog
                open={settingsOpen}
                onOpenChange={setSettingsOpen}
                streaming={state.streaming}
                themeMode={chat.themeMode}
                onThemeMode={chat.setThemeMode}
              />
            </Suspense>
          ) : null}
          {runtimeOpen ? (
            <Suspense fallback={null}>
              <RuntimeDialog
                key={state.activeSessionId}
                open={runtimeOpen}
                onOpenChange={setRuntimeOpen}
                page={runtimePage}
                onPageChange={setRuntimePage}
                streaming={state.streaming}
                dirty={dirty}
                data={runtime.data}
                error={runtime.error}
                refreshing={runtime.isFetching}
                onRefresh={() => {
                  void runtime.refetch();
                }}
                onPrompt={sendPrompt}
              />
            </Suspense>
          ) : null}
          {commandsOpen ? (
            <Suspense fallback={null}>
              <CommandPalette
                open={commandsOpen}
                onOpenChange={setCommandsOpen}
                busy={busy}
                connected={connected}
                onCommand={sendPrompt}
                onDraft={draft}
                actionAvailability={actionAvailability}
                onAction={runApplicationAction}
                onOpenRuntime={openRuntime}
                workspaceMode={workspaceMode}
              />
            </Suspense>
          ) : null}
          <Dialog
            open={pendingAction !== null}
            onOpenChange={(open) => {
              if (!open) {
                resolvePendingAction(false);
              }
            }}
          >
            <DialogContent showCloseButton={false}>
              <DialogHeader>
                <DialogTitle>{t("unsaved.files")}</DialogTitle>
                <DialogDescription>
                  {unsavedPrompt && t(unsavedPrompt.description)}
                </DialogDescription>
              </DialogHeader>
              <DialogFooter>
                <DialogClose render={<Button variant="outline" />}>
                  {unsavedPrompt && t(unsavedPrompt.cancel)}
                </DialogClose>
                <Button
                  variant="destructive"
                  onClick={() => {
                    resolvePendingAction(true);
                  }}
                >
                  {unsavedPrompt && t(unsavedPrompt.confirm)}
                </Button>
              </DialogFooter>
            </DialogContent>
          </Dialog>
          <Dialog open={approvalOpen}>
            <DialogContent
              showCloseButton={false}
              className="max-h-[85vh] overflow-y-auto sm:max-w-2xl"
            >
              <DialogTitle>{t("app.approval")}</DialogTitle>
              <DialogDescription>{t("app.review")}</DialogDescription>
              {pending.map((item) => (
                <ChatItemRow
                  key={item.id}
                  item={item}
                  onRespondAsk={chat.respondAsk}
                  onRespondPermission={chat.respondPermission}
                />
              ))}
              <div className="flex justify-end">
                <Button variant="outline" size="sm" onClick={chat.abort}>
                  {t("app.cancelOperation")}
                </Button>
              </div>
            </DialogContent>
          </Dialog>
          {plan ? <PlanDialog key={plan.id} plan={plan} /> : null}
          <Toaster />
        </McpAppContext.Provider>
      </TooltipProvider>
    </PreferencesContext.Provider>
  );
}
export default App;
