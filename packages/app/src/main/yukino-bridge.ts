// Native workspace and IPC host for a single Yukino SDK session.

import { execFile } from "node:child_process";
import { randomUUID } from "node:crypto";
import { existsSync, readFileSync, writeFileSync } from "node:fs";
import { homedir } from "node:os";
import { join } from "node:path";
import { isDeepStrictEqual, promisify } from "node:util";
import { Worker } from "node:worker_threads";

import {
  controlAgent,
  projectQueue,
  snapshotAgent,
} from "@main/agent-controls";
import { applyRuntimeAction } from "@main/agent-runtime";
import { draftAttachment } from "@main/attachments";
import { redactLogText, withIpcLogging } from "@main/logger";
import { ProjectError, resolveProject } from "@main/project";
import { Workspace } from "@main/workspace";
import { WorkspaceTerminal } from "@main/workspace-terminal";
import type { AgentControl } from "@shared/agent-types";
import { i18n, type ErrorKey } from "@shared/i18n";
import type {
  AskRequestPayload,
  BridgeEvent,
  CommandSummary,
  DraftAttachment,
  HistoryMessage,
  HistorySnapshot,
  InitState,
  ModelListResult,
  MessageDelivery,
  McpAppOperation,
  PermissionRequestPayload,
  PermissionResponse,
  ProviderInput,
  ResumeResult,
  SessionSummary,
  SettingsSnapshot,
  UsagePayload,
} from "@shared/ipc-types";
import type {
  RuntimeAction,
  RuntimeOverview,
  RuntimeSnapshot,
  SubagentSnapshot,
} from "@shared/workspace-types";
import { type AgentSession, createAgentSession } from "@yukino.js/yukino";
import { type AgentEvent } from "@yukino.js/yukino/agent";
import {
  configureBashSandbox,
  type AgentRuntime,
  type RuntimeSubagentEvent,
} from "@yukino.js/yukino/bootstrap";
import {
  isSteerableCommand,
  resolve,
  runSubagentCommand,
  SESSION_COMMAND_NAMES,
  type Command,
  type CommandContext,
} from "@yukino.js/yukino/commands";
import {
  type AppConfig,
  type PreferencesPatch,
  type ProviderConfig,
  type ThinkingLevel,
  ConfigError,
  RuntimePreferencesSchema,
  PreferencesPatchSchema,
  persistPreferences,
  DEFAULT_THINKING_LEVEL,
  THINKING_LEVELS,
  getSupportedThinkingLevels,
  globalConfigPath,
  loadConfig,
  memoryEnabled,
  persistDefaultProvider,
  persistModel,
  persistThinkingLevel,
  resolveDefaultProvider,
  saveProvider,
} from "@yukino.js/yukino/config";
import {
  expandAtRefsWithImages,
  type Message,
} from "@yukino.js/yukino/conversation";
import { recordInput } from "@yukino.js/yukino/history";
import {
  MAX_CLIPBOARD_IMAGE_BYTES,
  storeClipboardImage,
} from "@yukino.js/yukino/images";
import { discoverModels } from "@yukino.js/yukino/llm";
import { McpAppRequestSchema } from "@yukino.js/yukino/mcp";
import { type Decision } from "@yukino.js/yukino/permissions";
import { loadPlan } from "@yukino.js/yukino/plan-file";
import { buildPlanExecutionPrompt } from "@yukino.js/yukino/prompt";
import { RemoteMcpApps } from "@yukino.js/yukino/remote";
import {
  loadSession,
  listSessions,
  rebuildFromSession,
  requestProjectTrust,
} from "@yukino.js/yukino/session";
import {
  runFork,
  runInline,
  type SkillForkHost,
} from "@yukino.js/yukino/skills";
import {
  writePrivateFileAtomicallySync,
  projectKey,
} from "@yukino.js/yukino/storage";
import { spawnSubagent } from "@yukino.js/yukino/subagent";
import { BashTool, type Question } from "@yukino.js/yukino/tools";
import { parseUserBashCommand } from "@yukino.js/yukino/user-bash";
import {
  contentToText,
  hasMessageText,
  resolveToolPath,
} from "@yukino.js/yukino/utils";
import { getWorkflowService } from "@yukino.js/yukino/workflow";
import {
  BrowserWindow,
  dialog,
  clipboard,
  nativeTheme,
  nativeImage,
  app,
  shell,
  type WebContents,
} from "electron";
import type { Logger } from "pino";
import { z } from "zod";

const DEFAULT_THINKING = DEFAULT_THINKING_LEVEL;

const EVENT_CHANNEL = "yukino:event";
const THEME_CHANNEL = "yukino:theme";

let workspaceRenderer: WebContents | undefined;

function sendToWorkspace(event: BridgeEvent): void {
  if (workspaceRenderer && !workspaceRenderer.isDestroyed()) {
    workspaceRenderer.send(EVENT_CHANNEL, event);
  }
}

type StreamEvent = Extract<
  BridgeEvent,
  { type: "stream_text" | "thinking_text" | "tool_output" }
>;

let pendingStream: StreamEvent | undefined;
let streamTimer: ReturnType<typeof setTimeout> | undefined;

function flushStream(): void {
  clearTimeout(streamTimer);
  streamTimer = undefined;
  if (pendingStream) {
    const event = pendingStream;
    pendingStream = undefined;
    sendToWorkspace(event);
  }
}

function emit(event: BridgeEvent): void {
  switch (event.type) {
    case "stream_text":
    case "thinking_text":
      if (pendingStream?.type === event.type) {
        pendingStream.data.text += event.data.text;
      } else {
        flushStream();
        pendingStream = event;
      }
      if (pendingStream.data.text.length >= 65_536) {
        flushStream();
      }
      break;
    case "tool_output":
      if (
        pendingStream?.type === "tool_output" &&
        pendingStream.data.toolId === event.data.toolId
      ) {
        pendingStream.data.output += event.data.output;
      } else {
        flushStream();
        pendingStream = { ...event, data: { ...event.data } };
      }
      if (pendingStream.data.output.length >= 65_536) {
        flushStream();
      }
      break;
    default:
      flushStream();
      sendToWorkspace(event);
      return;
  }
  if (pendingStream) {
    streamTimer ??= setTimeout(flushStream, 16);
  }
}

function projectHistory(messages: Message[]): HistoryMessage[] {
  return messages.map((message) => ({
    role: message.role,
    content: contentToText(message.content),
    timestamp: 0,
    ...(message.userBash ? { userBash: message.userBash } : {}),
    ...(message.toolUses?.length
      ? {
          toolUses: message.toolUses.map((use) => ({
            toolUseId: use.toolUseId,
            toolName: use.toolName,
            arguments: use.arguments,
          })),
        }
      : {}),
    ...(message.toolResults?.length
      ? {
          toolResults: message.toolResults.map((result) => ({
            toolUseId: result.toolUseId,
            content: result.content,
            contentBlocks: result.contentBlocks,
            isError: result.isError,
          })),
        }
      : {}),
    ...(message.thinkingBlocks?.length
      ? {
          thinking: message.thinkingBlocks
            .map((block) => (block.type === "thinking" ? block.thinking : ""))
            .filter(Boolean)
            .join("\n"),
        }
      : {}),
  }));
}

/** Persisted workspace location. */
const StateSchema = z.object({ cwd: z.string().min(1).optional() });
type PersistedState = z.infer<typeof StateSchema>;

class StateStore {
  constructor(private readonly log: Logger) {}

  private get path(): string {
    return join(app.getPath("userData"), "state.json");
  }

  read(): PersistedState {
    try {
      if (!existsSync(this.path)) {
        return {};
      }
      return StateSchema.parse(JSON.parse(readFileSync(this.path, "utf-8")));
    } catch (err) {
      this.log.warn({ err }, "Could not read application state");
      return {};
    }
  }

  write(patch: PersistedState): void {
    try {
      writePrivateFileAtomicallySync(
        this.path,
        JSON.stringify({ ...this.read(), ...patch }, null, 2),
      );
    } catch (err) {
      this.log.warn({ err }, "Could not save application state");
    }
  }
}

export class YukinoBridge {
  private session: AgentSession | null = null;
  private lifetimeController = new AbortController();
  private get handle(): AgentRuntime | null {
    return this.session && !this.session.isDisposed
      ? this.session.runtime
      : null;
  }
  private workspace: Workspace | null = null;
  private readonly terminal = new WorkspaceTerminal();
  private mcpApps = new RemoteMcpApps();
  private initPromise: Promise<InitState> | null = null;
  private startupConfig: AppConfig | undefined;
  private publishedInit: InitState | undefined;
  private publishedPreferences: SettingsSnapshot["preferences"] | undefined;
  private projectIdentity: { cwd: string; key: string } | undefined;
  private readonly attachedRenderers = new WeakSet<WebContents>();
  private sessionListRead: {
    revision: number;
    promise: Promise<SessionSummary[]>;
  } | null = null;
  private sessionListRevision = 0;
  private sessionListWorker: Worker | null = null;
  private sessionListIdleTimer: ReturnType<typeof setTimeout> | undefined;
  private streaming = false;
  private wakeupTimer: ReturnType<typeof setInterval> | null = null;
  private workflowObserver: {
    service: NonNullable<ReturnType<typeof getWorkflowService>>;
    ready: Promise<void>;
    off: () => void;
  } | null = null;
  private disposing = false;
  private interrupted = false;
  private pendingPlan: { id: string; content: string; path: string } | null =
    null;
  private cwd: string;
  private readonly state: StateStore;
  private readonly log: Logger;
  /** All configured providers; drives settings. */
  private providers: ProviderConfig[] = [];
  /** Last usage snapshot, for /status. */
  private lastUsage = { inputTokens: 0, outputTokens: 0 };
  /** Abort controller for command runs (subagents, compaction) outside handle.run. */
  private commandController: AbortController | null = null;
  private modelListController: AbortController | null = null;

  private readonly pendingPermissions = new Map<
    string,
    {
      payload: PermissionRequestPayload;
      resolve: (response: PermissionResponse) => void;
    }
  >();
  private readonly pendingAsks = new Map<
    string,
    {
      payload: AskRequestPayload;
      resolve: (answers: Record<string, string>) => void;
    }
  >();

  private readonly subagents = new Map<string, SubagentSnapshot>();

  constructor(logger: Logger) {
    this.log = logger.child({ component: "agent" });
    this.state = new StateStore(logger.child({ component: "state" }));
    this.cwd = this.state.read().cwd || homedir();
  }

  // ---------- theme ----------

  getTheme(): "system" | "light" | "dark" {
    return nativeTheme.themeSource;
  }

  setTheme(mode: "system" | "light" | "dark"): void {
    nativeTheme.themeSource = mode;
    this.broadcastTheme();
  }

  applyTheme(): void {
    try {
      this.startupConfig = loadConfig(undefined, { allowEmptyProviders: true });
      const theme = this.startupConfig.theme;
      this.setTheme(theme === "auto" ? "system" : theme);
    } catch (err) {
      this.log.warn({ err }, "Could not load appearance settings");
      nativeTheme.themeSource = "system";
    }
    nativeTheme.on("updated", () => {
      this.broadcastTheme();
    });
  }

  private broadcastTheme(): void {
    const theme = nativeTheme.shouldUseDarkColors ? "dark" : "light";
    for (const window of BrowserWindow.getAllWindows()) {
      if (!window.isDestroyed()) {
        window.setBackgroundColor(theme === "dark" ? "#1e1e2e" : "#eff1f5");
        window.webContents.send(THEME_CHANNEL, theme);
      }
    }
  }

  // ---------- init ----------

  /** Loads config + initializes the agent stack for the current cwd. */
  async init(): Promise<InitState> {
    if (this.initPromise) {
      return this.initPromise;
    }
    if (this.handle) {
      return this.buildInitState(this.handle);
    }
    this.initPromise = this.initialize();
    try {
      return await this.initPromise;
    } finally {
      this.initPromise = null;
    }
  }

  private attachRenderer(sender: WebContents): void {
    if (this.attachedRenderers.has(sender)) {
      return;
    }
    this.attachedRenderers.add(sender);
    const onNavigation = (
      event: Electron.Event<Electron.WebContentsDidStartNavigationEventParams>,
    ): void => {
      if (event.isMainFrame && !event.isSameDocument) {
        this.attachedRenderers.delete(sender);
        sender.off("did-start-navigation", onNavigation);
      }
    };
    sender.on("did-start-navigation", onNavigation);

    const send = (event: BridgeEvent): void => {
      sender.send(EVENT_CHANNEL, event);
    };
    const handle = this.initPromise ? null : this.handle;
    if (handle && this.session) {
      send({ type: "preferences", data: this.session.getSettings() });
      send({ type: "init_state", data: this.buildInitState(handle) });
      send({ type: "history", data: this.readHistory() });
      send({ type: "run_state", data: { streaming: this.streaming } });
      send({
        type: "queue_changed",
        data: projectQueue(this.session.getQueue(), this.originalQueueText),
      });
    }
    for (const { payload } of this.pendingPermissions.values()) {
      send({ type: "permission_request", data: payload });
    }
    for (const { payload } of this.pendingAsks.values()) {
      send({ type: "ask_request", data: payload });
    }
    if (this.pendingPlan) {
      send({ type: "plan_approval", data: this.pendingPlan });
    }
  }

  private async initialize(): Promise<InitState> {
    const startupConfig = this.startupConfig;
    this.startupConfig = undefined;
    this.publishedPreferences = undefined;
    this.log.info("Initializing agent");
    try {
      this.cwd = await resolveProject(this.cwd);
      this.startWorkspace();
      const configPath = globalConfigPath();
      let config: AppConfig;
      try {
        config =
          startupConfig ?? loadConfig(undefined, { allowEmptyProviders: true });
      } catch (error) {
        this.log.error({ err: error }, "Could not load provider configuration");
        return this.initError("providerConfig", {
          kind: "config",
          configPath,
          details: error instanceof Error ? error.message : String(error),
        });
      }
      if (config.providers.length === 0) {
        return this.initError("addProvider", {
          kind: "config",
          configPath,
        });
      }

      this.providers = config.providers;
      const handle = await this.createHandle(config);
      this.startNotificationWakeup();
      this.broadcastPreferences();
      this.state.write({ cwd: this.cwd });

      const okState = this.buildInitState(handle);
      this.log.info(
        {
          sessionId: handle.sessionId,
          model: handle.provider.model,
          protocol: handle.provider.protocol,
        },
        "Agent initialized",
      );
      this.publishedInit = okState;
      emit({ type: "init_state", data: okState });
      return okState;
    } catch (error) {
      this.log.error({ err: error }, "Agent initialization failed");
      this.disposeWorkspace();
      return this.initError(
        error instanceof ProjectError
          ? error.key
          : error instanceof ConfigError
            ? error
            : "initialization",
        {
          kind:
            error instanceof ProjectError
              ? "project"
              : error instanceof ConfigError
                ? "config"
                : "runtime",
          details:
            error instanceof ProjectError
              ? error.path
              : error instanceof Error
                ? error.message
                : String(error),
        },
      );
    }
  }

  private disposeWorkspace(): void {
    this.terminal.stop();
    this.workspace?.dispose();
    this.workspace = null;
  }

  private startWorkspace(): void {
    if (this.workspace) {
      return;
    }
    this.workspace = new Workspace(
      this.cwd,
      (paths) => {
        emit({ type: "workspace_changed", data: { cwd: this.cwd, paths } });
      },
      (path) => {
        this.handle?.fileHistory.trackEdit(path);
        this.handle?.fileStateCache.delete(path);
      },
      (error) => {
        this.log.warn({ err: error }, "Workspace watcher failed");
      },
    );
  }

  private buildInitState(handle: AgentRuntime): InitState & { ok: true } {
    if (this.projectIdentity?.cwd !== handle.cwd) {
      this.projectIdentity = { cwd: handle.cwd, key: projectKey(handle.cwd) };
    }
    return {
      ok: true,
      cwd: handle.cwd,
      projectKey: this.projectIdentity.key,
      providerName: handle.provider.name,
      model: handle.provider.model,
      sessionId: handle.sessionId,
      permissionMode: handle.permissionMode,
      contextWindow: handle.contextWindow,
      thinkingLevel: this.currentThinkingLevel(handle),
    };
  }

  private currentThinkingLevel(handle: AgentRuntime): ThinkingLevel {
    return (
      handle.client.getThinkingLevel?.() ??
      handle.provider.thinking ??
      DEFAULT_THINKING
    );
  }

  private supportedThinkingLevels(handle: AgentRuntime): ThinkingLevel[] {
    return [
      ...(handle.client.getSupportedThinkingLevels?.() ??
        getSupportedThinkingLevels(handle.provider)),
    ];
  }

  private initError(
    error: ErrorKey | ConfigError,
    context: {
      kind?: "project" | "config" | "runtime";
      details?: string;
      configPath?: string;
    } = {},
  ): InitState {
    const errorKey = typeof error === "string" ? error : undefined;
    this.log.warn(
      { kind: context.kind, errorKey },
      "Agent initialization unavailable",
    );
    const failure: InitState = {
      ok: false,
      errorKey,
      error:
        typeof error === "string" ? i18n.t(`errors.${error}`) : error.message,
      cwd: this.workspace?.cwd,
      ...context,
    };
    this.publishedInit = failure;
    emit({ type: "init_state", data: failure });
    return failure;
  }

  private async createHandle(config: AppConfig): Promise<AgentRuntime> {
    const askUser = this.createAsker();
    this.lifetimeController = new AbortController();
    const session = await createAgentSession({
      cwd: this.cwd,
      signal: this.lifetimeController.signal,
      configPath: globalConfigPath(),
      config: { enable_memory: memoryEnabled(config) },
      permissions: config.permission_mode ?? "default",
      trackFileChanges: true,
      onBeforeFileEdit: (path) => this.workspace?.captureBeforeEdit(path),
      askUser,
      onPermissionRequest: this.createPermissionCallback(),
      onTrustRequest: (request) =>
        requestProjectTrust(this.createAsker("project_trust"), request),
      planApproval: (request) => this.requestPlan(request.plan, request.signal),
    });
    this.session = session;
    session.subscribe((event) => {
      if (event.type === "tool_output") {
        emit({ type: "tool_output", data: event.payload });
      } else if (event.type === "subagent") {
        this.reportSubagent(event.payload);
      } else if (event.type === "queue_changed") {
        // The SDK publishes before returning the receipt to the sender.
        queueMicrotask(() => {
          if (
            session === this.session &&
            event.sessionId === session.sessionId
          ) {
            this.syncQueue(session);
          }
        });
      } else if (event.type === "session_changed") {
        this.clearWorkflowObserver();
        if (this.cwd !== session.cwd) {
          this.disposeWorkspace();
          this.cwd = session.cwd;
          this.state.write({ cwd: this.cwd });
          this.startWorkspace();
        }
        this.resetSessionUi();
        this.sessionListRevision++;
        emit({
          type: "session_changed",
          data: { sessionId: session.sessionId, cwd: session.cwd },
        });
        this.broadcastUpdatedState(session.runtime);
        this.broadcastPreferences();
        emit({ type: "history", data: this.readHistory() });
      } else if (event.type === "task_changed") {
        emit({ type: "runtime_changed" });
      } else if (event.type === "run_started") {
        this.setStreaming(true);
      } else if (event.type === "run_settled") {
        void session
          .waitForIdle()
          .then(() => {
            if (this.session === session && !session.isDisposed) {
              this.setStreaming(false);
              this.broadcastUpdatedState(session.runtime);
            }
          })
          .catch((error: unknown) => {
            this.log.error({ err: error }, "Run settlement failed");
          });
      } else if (event.source === "agent" || event.type === "compact") {
        this.emitAgentEvent({
          type: event.type,
          ...event.payload,
        } as AgentEvent);
      }
    });
    return session.runtime;
  }

  private readHistory(): HistorySnapshot {
    const session = this.session!;
    return {
      sessionId: session.sessionId,
      messages: projectHistory(
        rebuildFromSession(loadSession(session.cwd, session.sessionId), {
          includeExcludedUserBash: true,
        }),
      ),
    };
  }

  private planResponse:
    ((choice: "approve" | { feedback: string } | "deny") => void) | null = null;

  private requestPlan(
    content: string,
    signal?: AbortSignal,
  ): Promise<"approve" | { feedback: string } | "deny"> {
    return new Promise((resolve) => {
      const finish = (
        choice: "approve" | { feedback: string } | "deny",
      ): void => {
        signal?.removeEventListener("abort", cancel);
        this.pendingPlan = null;
        this.planResponse = null;
        emit({ type: "plan_approval", data: null });
        resolve(choice);
      };
      const cancel = (): void => {
        finish("deny");
      };
      this.planResponse = finish;
      this.pendingPlan = {
        id: randomUUID(),
        content,
        path: this.handle?.planFilePath ?? "",
      };
      emit({ type: "plan_approval", data: this.pendingPlan });
      signal?.addEventListener("abort", cancel, { once: true });
      if (signal?.aborted) {
        cancel();
      }
    });
  }

  private reportSubagent(event: RuntimeSubagentEvent): void {
    const previous = this.subagents.get(event.toolCallId);
    const snapshot: SubagentSnapshot = previous ?? {
      id: event.toolCallId,
      role: event.role,
      background: event.background,
      status: "running",
      tools: 0,
      turns: 0,
      activity: "",
    };
    if (event.type === "finished") {
      snapshot.status = event.status;
      snapshot.activity = "";
    } else if (event.type === "tool_use") {
      snapshot.tools++;
      snapshot.activity = event.toolName;
    } else if (event.type === "turn_complete") {
      snapshot.turns++;
    }
    this.subagents.set(event.toolCallId, snapshot);
    emit({ type: "subagent", data: event });
  }

  private async ensureHandle(): Promise<AgentRuntime | null> {
    if (this.handle) {
      return this.handle;
    }
    const state = await this.init();
    if (!state.ok) {
      throw new Error(state.error);
    }
    return this.handle;
  }

  // ---------- ask & permission bridges ----------

  /** AskUserQuestion tool callback → renderer dialog → answers. */
  private createAsker(
    purpose: AskRequestPayload["purpose"] = "question",
  ): (
    questions: Question[],
    signal?: AbortSignal,
  ) => Promise<Record<string, string>> {
    return (questions, signal) => {
      const id = `ask-${randomUUID()}`;
      const payload: AskRequestPayload = { id, questions, purpose };
      emit({ type: "ask_request", data: payload });
      return new Promise<Record<string, string>>((resolve) => {
        const cancel = (): void => {
          if (this.pendingAsks.delete(id)) {
            emit({ type: "ask_resolved", data: { id } });
            resolve({});
          }
        };
        this.pendingAsks.set(id, {
          payload,
          resolve: (answers) => {
            signal?.removeEventListener("abort", cancel);
            emit({ type: "ask_resolved", data: { id } });
            resolve(answers);
          },
        });
        signal?.addEventListener("abort", cancel, { once: true });
        if (signal?.aborted) {
          cancel();
        }
      });
    };
  }

  /** PermissionRequestHandler → renderer card → decision. */
  private createPermissionCallback(): (
    toolName: string,
    args: Record<string, unknown>,
    decision: Decision,
    toolCallId: string,
    signal?: AbortSignal,
    source?: { agentName: string; cwd: string },
  ) => Promise<PermissionResponse> {
    return (toolName, args, decision, toolCallId, signal, source) => {
      const id = `perm-${randomUUID()}`;
      const payload: PermissionRequestPayload = {
        id,
        toolCallId,
        toolName,
        args,
        reason: decision.reason,
        ...(decision.rememberPatterns
          ? { rememberPatterns: decision.rememberPatterns }
          : {}),
        ...(source ? { source } : {}),
      };
      emit({ type: "permission_request", data: payload });
      return new Promise<PermissionResponse>((resolve) => {
        const cancel = (): void => {
          if (this.pendingPermissions.delete(id)) {
            emit({
              type: "permission_resolved",
              data: { id, response: "deny" },
            });
            resolve("deny");
          }
        };
        this.pendingPermissions.set(id, {
          payload,
          resolve: (response) => {
            signal?.removeEventListener("abort", cancel);
            emit({ type: "permission_resolved", data: { id, response } });
            resolve(response);
          },
        });
        signal?.addEventListener("abort", cancel, { once: true });
        if (signal?.aborted) {
          cancel();
        }
      });
    };
  }

  respondPermission(id: string, response: PermissionResponse): void {
    const pending = this.pendingPermissions.get(id);
    this.pendingPermissions.delete(id);
    pending?.resolve(response);
  }

  respondAsk(id: string, answers: Record<string, string>): void {
    const pending = this.pendingAsks.get(id);
    this.pendingAsks.delete(id);
    pending?.resolve(answers);
  }

  // ---------- run loop ----------

  private setStreaming(value: boolean): void {
    if (this.streaming === value) {
      return;
    }
    if (value) {
      this.workspace?.start();
      this.interrupted = false;
    }
    this.streaming = value;
    if (!value) {
      this.sessionListRevision++;
    }
    emit({ type: "run_state", data: { streaming: value } });
  }

  /** Sends a user message, or steers/queues it when a run is active. */
  async send(
    text: string,
    delivery: MessageDelivery = "steer",
    inputId: string = randomUUID(),
  ): Promise<void> {
    if (delivery !== "steer" && delivery !== "followUp") {
      throw new Error(i18n.t("errors.delivery"));
    }
    const trimmed = text.trim();
    if (!hasMessageText(trimmed)) {
      return;
    }
    const handle = await this.ensureHandle();
    if (!handle) {
      throw new Error(i18n.t("errors.noAgent"));
    }
    const bash = parseUserBashCommand(trimmed);
    const parsed = resolve(trimmed, handle.cmdRegistry);
    const session = this.session!;
    const queueCommand =
      parsed &&
      isSteerableCommand(parsed.command) &&
      (this.streaming || session.isBusy);
    const announce = (): void => {
      emit({ type: "user_input", data: { id: inputId, text: trimmed } });
    };
    if (bash || (parsed && !queueCommand)) {
      this.assertIdle();
      announce();
      if (bash) {
        await this.runUserBash(handle, bash.command, bash.excludeFromContext);
      } else if (parsed?.name === "goal") {
        await this.runLoop(handle, trimmed);
      } else if (parsed) {
        await this.runCommandInternal(handle, parsed.name, parsed.args);
      }
      return;
    }

    const sessionId = session.sessionId;
    const expanded = queueCommand
      ? null
      : await this.preparePrompt(trimmed, session.cwd);
    if (session !== this.session || sessionId !== session.sessionId) {
      throw new Error(i18n.t("errors.messageSession"));
    }
    if (expanded !== null && !this.streaming && !session.isBusy) {
      announce();
      await this.runPrompt(session, expanded);
      return;
    }
    const controller = new AbortController();
    const receipt =
      expanded === null
        ? session.queuePromptCommand(trimmed, delivery, controller.signal)
        : delivery === "steer"
          ? session.steer(expanded, { signal: controller.signal })
          : session.followUp(expanded, { signal: controller.signal });
    if (!receipt) {
      return;
    }
    this.queuedMessages.set(receipt.id, {
      controller,
      text: trimmed,
      sessionId,
    });
    void receipt.completion.then(() => this.queuedMessages.delete(receipt.id));
  }

  private readonly queuedMessages = new Map<
    string,
    { controller: AbortController; text: string; sessionId: string }
  >();
  private readonly originalQueueText = (id: string): string | undefined =>
    this.queuedMessages.get(id)?.text;

  private syncQueue(session: AgentSession): void {
    const entries = session.getQueue();
    const remaining = new Set(entries.map((entry) => entry.id));
    for (const [id, { text, sessionId }] of this.queuedMessages) {
      if (sessionId === session.sessionId && !remaining.has(id)) {
        this.queuedMessages.delete(id);
        emit({ type: "user_input", data: { id, text } });
      }
    }
    emit({
      type: "queue_changed",
      data: projectQueue(entries, this.originalQueueText),
    });
  }

  private cancelQueuedMessage(id: string): string {
    const message = this.queuedMessages.get(id);
    if (
      !message ||
      !this.session?.getQueue().some((entry) => entry.id === id)
    ) {
      throw new Error(i18n.t("errors.dequeued"));
    }
    this.queuedMessages.delete(id);
    message.controller.abort();
    return message.text;
  }

  private async preparePrompt(text: string, cwd: string) {
    const expanded = await expandAtRefsWithImages(text, cwd);
    return typeof expanded === "string"
      ? expanded
      : {
          text: expanded
            .filter((block) => block.type === "text")
            .map((block) => block.text)
            .join("\n"),
          attachments: expanded.filter((block) => block.type !== "text"),
        };
  }

  private async runLoop(
    handle: AgentRuntime,
    text: string | null,
  ): Promise<void> {
    if (text === null) {
      await this.session!.continueRun();
      return;
    }
    const session = this.session!;
    const sessionId = session.sessionId;
    const expanded = await this.preparePrompt(text, handle.cwd);
    if (session !== this.session || sessionId !== session.sessionId) {
      throw new Error(i18n.t("errors.commandSession"));
    }
    await this.runPrompt(session, expanded);
  }

  private async runPrompt(
    session: AgentSession,
    input: Parameters<AgentSession["prompt"]>[0],
  ): Promise<void> {
    this.setStreaming(true);
    try {
      const result = await session.prompt(input);
      if (result.status === "failed") {
        this.log.warn({ stopReason: result.stopReason }, "Agent run failed");
      }
    } finally {
      if (session === this.session) {
        this.setStreaming(session.isBusy);
      }
    }
  }

  private startNotificationWakeup(): void {
    if (this.disposing) {
      return;
    }
    if (this.wakeupTimer) {
      clearInterval(this.wakeupTimer);
    }
    this.wakeupTimer = setInterval(() => {
      const handle = this.handle;
      if (
        !handle ||
        this.streaming ||
        this.disposing ||
        this.pendingPlan ||
        this.interrupted
      ) {
        return;
      }
      if (
        handle.backgroundTaskManager.hasNotifications() ||
        handle.teamManager.hasLeaderNotifications()
      ) {
        void this.runLoop(handle, null).catch((error: unknown) => {
          this.log.warn({ err: error }, "Background wake-up failed");
        });
      }
    }, 500);
    this.wakeupTimer.unref();
  }

  private async runUserBash(
    handle: AgentRuntime,
    command: string,
    excludeFromContext: boolean,
  ): Promise<void> {
    if (!command) {
      throw new Error(i18n.t("errors.emptyCommand"));
    }
    this.setStreaming(true);
    try {
      await this.session!.userBash(command, { excludeFromContext });
    } finally {
      this.completeRun(handle);
    }
  }

  private completeRun(_handle: AgentRuntime): void {
    this.setStreaming(false);
    if (this.handle) {
      this.broadcastUpdatedState(this.handle);
    }
  }

  abort(): void {
    this.interrupted = true;
    if (this.initPromise && !this.session) {
      this.lifetimeController.abort();
    }
    for (const id of this.pendingAsks.keys()) {
      this.respondAsk(id, {});
    }
    for (const id of this.pendingPermissions.keys()) {
      this.respondPermission(id, "deny");
    }
    this.planResponse?.("deny");
    this.commandController?.abort();
    void this.session?.abort("all").catch((error: unknown) => {
      this.log.error({ err: error }, "Could not stop agent");
    });
  }

  private emitAgentEvent(event: AgentEvent): void {
    switch (event.type) {
      case "stream_text":
        emit({ type: "stream_text", data: { text: event.text } });
        break;
      case "thinking_text":
        emit({ type: "thinking_text", data: { text: event.text } });
        break;
      case "tool_use": {
        const path = event.args.file_path ?? event.args.notebook_path;
        const workspacePath =
          this.workspace &&
          typeof path === "string" &&
          ["EditFile", "WriteFile", "ReadFile"].includes(event.toolName)
            ? this.workspace.projectFilePath(resolveToolPath(this.cwd, path))
            : undefined;
        emit({
          type: "tool_use",
          data: {
            toolId: event.toolId,
            toolName: event.toolName,
            args: event.args,
            workspacePath,
          },
        });
        break;
      }
      case "tool_result":
        if (event.mcpApp && this.handle) {
          this.mcpApps.register(
            {
              toolId: event.toolId,
              toolName: event.toolName,
              output: event.output,
              isError: event.isError,
              elapsed: event.elapsed,
              mcpApp: event.mcpApp,
            },
            this.handle,
          );
        }
        emit({
          type: "tool_result",
          data: {
            toolId: event.toolId,
            toolName: event.toolName,
            output: event.output,
            mcpApp: event.mcpApp,
            contentBlocks: event.contentBlocks,
            isError: event.isError,
            elapsed: event.elapsed,
          },
        });
        break;
      case "turn_complete":
        emit({ type: "turn_complete" });
        break;
      case "loop_complete":
        emit({ type: "loop_complete", data: { stopReason: event.stopReason } });
        break;
      case "usage":
        this.lastUsage = {
          inputTokens: event.usage.inputTokens,
          outputTokens: event.usage.outputTokens,
        };
        emit({
          type: "usage",
          data: {
            inputTokens: event.usage.inputTokens,
            outputTokens: event.usage.outputTokens,
            cacheReadInputTokens: event.usage.cacheReadInputTokens,
            cacheCreationInputTokens: event.usage.cacheCreationInputTokens,
          } satisfies UsagePayload,
        });
        break;
      case "error":
        this.log.error(
          { err: event.error, sessionId: this.handle?.sessionId },
          "Agent reported an error",
        );
        emit({ type: "error", data: { message: event.error.message } });
        break;
      case "compact":
        emit({ type: "compact", data: { message: event.message } });
        break;
      case "retry":
        this.log.warn(
          {
            reason: redactLogText(event.reason),
            delay: event.delay,
            sessionId: this.handle?.sessionId,
          },
          "Agent retrying",
        );
        emit({
          type: "retry",
          data: { reason: event.reason, delay: event.delay },
        });
        break;
      case "thinking_complete":
      case "steering_delivered":
      case "permission_request":
        // No renderer representation needed.
        break;
    }
  }

  // ---------- sessions & folder ----------

  async newSession(): Promise<{ sessionId: string }> {
    const handle = await this.ensureHandle();
    if (!handle) {
      return { sessionId: "" };
    }
    this.assertIdle();
    this.resetSessionUi();
    await this.session!.newSession();
    this.lastUsage = { inputTokens: 0, outputTokens: 0 };
    return { sessionId: this.session!.sessionId };
  }

  listSessions(): Promise<SessionSummary[]> {
    if (this.disposing) {
      return Promise.resolve([]);
    }
    if (this.sessionListRead) {
      const { revision, promise } = this.sessionListRead;
      return revision === this.sessionListRevision
        ? promise
        : promise.then(() => this.listSessions());
    }
    clearTimeout(this.sessionListIdleTimer);
    const worker = this.sessionListWorker ?? this.startSessionListWorker();
    const promise = new Promise<SessionSummary[]>((resolve, reject) => {
      const finish = (): void => {
        worker.off("message", onMessage);
        worker.off("error", onError);
        worker.off("exit", onExit);
      };
      const onMessage = (sessions: SessionSummary[]): void => {
        finish();
        resolve(sessions);
      };
      const onError = (error: Error): void => {
        finish();
        reject(error);
      };
      const onExit = (code: number): void => {
        onError(new Error(i18n.t("errors.historyWorker", { code })));
      };
      worker.once("message", onMessage);
      worker.once("error", onError);
      worker.once("exit", onExit);
      worker.postMessage(null);
    }).finally(() => {
      this.sessionListRead = null;
      if (this.sessionListWorker === worker && !this.disposing) {
        this.sessionListIdleTimer = setTimeout(() => {
          this.sessionListWorker = null;
          void worker.terminate();
        }, 30_000);
        this.sessionListIdleTimer.unref();
      }
    });
    this.sessionListRead = { revision: this.sessionListRevision, promise };
    return promise;
  }

  private startSessionListWorker(): Worker {
    const worker = new Worker(join(__dirname, "session-list.cjs"));
    worker.once("exit", () => {
      if (this.sessionListWorker === worker) {
        this.sessionListWorker = null;
        clearTimeout(this.sessionListIdleTimer);
      }
    });
    worker.unref();
    this.sessionListWorker = worker;
    return worker;
  }

  async resumeSession(sessionId: string, cwd?: string): Promise<ResumeResult> {
    this.assertIdle();
    const target = await resolveProject(cwd ?? this.cwd);
    const switchedCwd = target !== this.cwd;
    await this.ensureHandle();
    if (!this.session) {
      throw new Error(i18n.t("errors.noAgent"));
    }
    await this.session.resume(sessionId, { cwd: target, destination: target });
    return {
      sessionId: this.session.sessionId,
      cwd: this.session.cwd,
      switchedCwd,
    };
  }

  async selectFolder(): Promise<{ cwd: string | null }> {
    this.assertIdle();
    const result = await dialog.showOpenDialog({
      title: i18n.t("native.folder"),
      defaultPath: this.cwd,
      properties: ["openDirectory", "createDirectory"],
    });
    if (result.canceled || result.filePaths.length === 0) {
      return { cwd: null };
    }
    const selected = result.filePaths[0];
    const cwd = await resolveProject(selected);
    await this.initPromise;
    if (this.handle && this.cwd === cwd) {
      return { cwd: null };
    }
    await this.reinit(cwd);
    return { cwd: selected };
  }

  private async reinit(cwd: string): Promise<void> {
    this.clearWorkflowObserver();
    if (this.wakeupTimer) {
      clearInterval(this.wakeupTimer);
    }
    this.wakeupTimer = null;
    if (this.streaming) {
      this.abort();
    }
    const session = this.session;
    this.session = null;
    await session?.dispose();
    this.resetSessionUi();
    this.disposeWorkspace();
    this.cwd = cwd;
    this.lastUsage = { inputTokens: 0, outputTokens: 0 };
    await this.init();
  }

  // ---------- slash commands ----------

  /** Slash commands surfaced in the composer panel. */
  async listCommands(): Promise<CommandSummary[]> {
    const handle = await this.ensureHandle();
    if (!handle) {
      return [];
    }
    const commands: CommandSummary[] = handle.cmdRegistry
      .listCommands()
      .filter(
        (command) =>
          !command.isSkill && !SESSION_COMMAND_NAMES.has(command.name),
      )
      .map((command) => ({
        isSkill: false,
        name: command.name,
        description: command.description,
        type: command.type,
      }));
    for (const skill of handle.skillCatalog?.list() ?? []) {
      if (!commands.some((command) => command.name === skill.name)) {
        commands.push({
          isSkill: true,
          name: skill.name,
          description: skill.description,
          type:
            handle.skillCatalog?.get(skill.name)?.meta.mode === "fork"
              ? "skill_fork"
              : "prompt",
        });
      }
    }
    for (const [name, description] of Object.entries({
      reload: i18n.t("commands.reload"),
      settings: i18n.t("commands.settings"),
      retry: i18n.t("commands.retry"),
      warming: i18n.t("commands.warming"),
      provider: i18n.t("commands.switchProvider"),
    })) {
      if (!commands.some((command) => command.name === name)) {
        commands.push({ name, description, type: "local_ui", isSkill: false });
      }
    }
    return commands.sort((a, b) => a.name.localeCompare(b.name));
  }

  /** Executes a slash command; results stream back as BridgeEvents. */
  async runCommand(input: string): Promise<void> {
    this.assertIdle();
    const handle = await this.ensureHandle();
    if (!handle) {
      return;
    }
    const parsed = resolve(input, handle.cmdRegistry);
    if (!parsed) {
      return;
    }
    if (parsed.name === "goal") {
      await this.runLoop(handle, input);
      return;
    }
    await this.runCommandInternal(handle, parsed.name, parsed.args);
  }

  private async runCommandInternal(
    handle: AgentRuntime,
    name: string,
    args: string,
  ): Promise<void> {
    if (
      [
        "reload",
        "settings",
        "retry",
        "warming",
        "session",
        "provider",
      ].includes(name)
    ) {
      await this.runLocalUiCommand(handle, name, args);
      return;
    }
    const cmd = handle.cmdRegistry.find(name);
    const skill = handle.skillCatalog?.get(name);
    if (skill && (!cmd || cmd.isSkill)) {
      if (skill.meta.mode === "fork") {
        await this.runSkillFork(handle, name, args);
      } else {
        const prompt = runInline(skill, args, {
          activateSkill: (skillName, body) => {
            handle.activeSkills.set(skillName, body);
          },
        });
        await this.runLoop(handle, prompt);
      }
      return;
    }
    if (!cmd) {
      emit({
        type: "error",
        data: {
          message: i18n.t("commands.unknown", { name }),
        },
      });
      return;
    }

    switch (cmd.type) {
      case "local":
        await this.runLocalCommand(handle, cmd, args);
        return;
      case "local_ui":
        await this.runLocalUiCommand(handle, name, args);
        return;
      case "prompt":
        await this.runPromptCommand(handle, cmd, args);
        return;
      case "skill_fork":
        await this.runSkillFork(handle, name, args);
        return;
    }
  }

  /** Mirrors the WS server's CommandContext so local handlers behave identically. */
  private buildCommandContext(
    handle: AgentRuntime,
    args: string,
  ): CommandContext {
    return {
      cwd: handle.cwd,
      args,
      permissionMode: () => handle.permissionMode,
      tokenCount: () =>
        [this.lastUsage.inputTokens, this.lastUsage.outputTokens] as const,
      toolCount: () => handle.registry.listTools().length,
      memoryList: () =>
        handle.memoryEnabled
          ? handle.memoryManager.getMemories().map((m) => m.name)
          : [],
      model: handle.provider.model,
      thinkingLevel: () => this.currentThinkingLevel(handle),
      availableThinkingLevels: () => this.supportedThinkingLevels(handle),
      setThinkingLevel: handle.client.setThinkingLevel
        ? (level) => {
            handle.client.setThinkingLevel?.(level);
            handle.provider.thinking =
              handle.client.getThinkingLevel?.() ?? level;
          }
        : undefined,
      persistThinkingLevel: (level) => {
        persistThinkingLevel(handle.provider.base_url, level);
      },
    };
  }

  private async runLocalCommand(
    handle: AgentRuntime,
    cmd: Command,
    args: string,
  ): Promise<void> {
    // Placeholder-token handlers are intercepted by name (server parity).
    if (cmd.name === "memory") {
      emit({
        type: "system",
        data: { message: this.buildMemoryStatus(handle, args) },
      });
      return;
    }
    if (cmd.name === "status") {
      emit({
        type: "system",
        data: { message: this.buildSessionStatus(handle) },
      });
      return;
    }
    if (cmd.name === "mcp") {
      if (args.trim() === "reload") {
        await this.reloadResources();
      }
      emit({ type: "open_runtime", page: "mcp" });
      return;
    }
    if (cmd.name === "thinking" && !args.trim()) {
      emit({ type: "open_settings" });
      return;
    }
    const result = cmd.handler(this.buildCommandContext(handle, args));
    emit({ type: "system", data: { message: result, markdown: cmd.markdown } });
    if (cmd.name === "thinking") {
      this.broadcastUpdatedState(handle);
    }
  }

  private async runLocalUiCommand(
    handle: AgentRuntime,
    name: string,
    args: string,
  ): Promise<void> {
    switch (name) {
      case "quit":
        app.quit();
        return;
      case "clear": {
        await this.newSession();
        return;
      }

      case "compact":
        await this.runCompact(handle, args.trim());
        return;

      case "reload":
        await this.reloadResources();
        return;
      case "settings":
        emit({ type: "open_settings" });
        return;
      case "retry":
        if (args.trim() === "abort") {
          this.session!.abortRetry();
        } else if (["on", "off"].includes(args.trim())) {
          this.session!.setAutoRetry(args.trim() === "on");
        }
        emit({
          type: "system",
          data: {
            message: i18n.t("commands.autoRetry", {
              state: i18n.t(
                this.session!.getSettings().values.auto_retry
                  ? "status.on"
                  : "status.off",
              ),
            }),
          },
        });
        return;
      case "session":
        emit({ type: "open_runtime", page: "session" });
        return;
      case "warming":
        emit({ type: "open_runtime", page: "controls" });
        return;
      case "login":
      case "provider":
        emit({ type: "open_settings" });
        return;

      case "model":
        if (args.trim()) {
          await this.setModelInternal(handle, args.trim());
          return;
        }
        emit({ type: "open_settings" });
        return;

      case "resume":
        await this.runResume(handle, args.trim());
        return;

      case "workflows": {
        const [action, id] = args.trim().split(/\s+/u);
        if (!action) {
          emit({ type: "open_runtime", page: "workflows" });
          return;
        }
        if (action === "resume" && id) {
          await this.executeControl({
            type: "workflow_run",
            input: { resumeFromRunId: id },
          });
          emit({ type: "open_runtime", page: "workflows" });
          return;
        }
        const service = getWorkflowService(handle.registry);
        const message = service
          ? await service.command(args, {
              cwd: handle.cwd,
              permissionChecker: handle.checker,
              onPermissionRequest: this.createPermissionCallback(),
            })
          : i18n.t("errors.workflowService");
        emit({ type: "system", data: { message } });
        return;
      }
      case "rewind":
        emit({ type: "open_runtime", page: "history" });
        return;
      case "sandbox": {
        this.assertIdle();
        const mode = args.trim();
        if (["auto", "manual", "off"].includes(mode)) {
          const bash = handle.registry.getInstanceOf("Bash", BashTool);
          if (bash?.sandbox) {
            await bash.sandbox.dispose?.();
            bash.sandbox = null;
          }
          await configureBashSandbox(
            handle.registry,
            handle.cwd,
            { enabled: mode !== "off", auto_allow: mode === "auto" },
            handle.checker,
          );
        }
        emit({
          type: "system",
          data: {
            message:
              i18n.t("commands.sandbox", {
                state: i18n.t(
                  handle.checker.sandboxEnabled ? "status.on" : "status.off",
                ),
              }) + "\n/sandbox auto | manual | off",
          },
        });
        return;
      }
      case "worktree": {
        const { stdout } = await promisify(execFile)(
          "git",
          ["worktree", "list"],
          { cwd: handle.cwd },
        );
        emit({ type: "system", data: { message: stdout } });
        return;
      }
      case "skills": {
        if (args.trim() === "reload") {
          await this.reloadResources();
        }
        const skills = handle.skillCatalog?.list() ?? [];
        if (skills.length === 0) {
          emit({
            type: "system",
            data: { message: i18n.t("commands.noSkills") },
          });
        } else {
          const lines = skills.map(
            (skill) => `  ${skill.name}: ${skill.description}`,
          );
          emit({
            type: "system",
            data: {
              message: i18n.t("commands.skills", {
                count: skills.length,
                lines: lines.join("\n"),
              }),
            },
          });
        }
        return;
      }

      default:
        throw new Error(i18n.t("commands.unknownDesktop", { name }));
    }
  }

  private async runPromptCommand(
    handle: AgentRuntime,
    cmd: Command,
    args: string,
  ): Promise<void> {
    const prompt = cmd.handler(this.buildCommandContext(handle, args));
    const displayText = args ? `/${cmd.name} ${args}` : `/${cmd.name}`;

    if (cmd.agent) {
      const agent = cmd.agent;
      // Foreground subagent command (/plan, /review) — the agent runs on the
      // parent registry/conversation but reports through its own events.
      this.setStreaming(true);
      const controller = new AbortController();
      this.commandController = controller;
      try {
        const result = await this.session!.runHostOperation(
          async (_runtime, signal) =>
            runSubagentCommand(agent, prompt, displayText, {
              cwd: handle.cwd,
              sessionId: handle.sessionId,
              registry: handle.registry,
              conversation: handle.conv,
              permissionChecker: handle.checker,
              onPermissionRequest: this.createPermissionCallback(),
              abortSignal: AbortSignal.any([controller.signal, signal]),
              onEvent: (event) => {
                this.emitAgentEvent(event);
              },
            }),
        );
        if (
          cmd.agent === "plan" &&
          !result.isError &&
          !controller.signal.aborted
        ) {
          const choice = await this.requestPlan(
            loadPlan(handle) ?? "",
            controller.signal,
          );
          if (choice === "approve") {
            handle.checker.exitPlanMode("default");
            await this.runLoop(
              handle,
              buildPlanExecutionPrompt(loadPlan(handle) ?? ""),
            );
          } else if (typeof choice === "object") {
            await this.runLoop(handle, choice.feedback);
          }
        }
      } catch (error) {
        const message = error instanceof Error ? error.message : String(error);
        emit({ type: "error", data: { message } });
      } finally {
        this.commandController = null;
        this.completeRun(handle);
      }
      return;
    }

    await this.runLoop(handle, prompt);
  }

  private async runSkillFork(
    handle: AgentRuntime,
    name: string,
    args: string,
  ): Promise<void> {
    const skill = handle.skillCatalog?.get(name);
    if (!skill) {
      emit({
        type: "system",
        data: { message: i18n.t("commands.missingSkill", { name }) },
      });
      return;
    }
    this.setStreaming(true);
    const controller = new AbortController();
    this.commandController = controller;
    const activity = {
      toolCallId: `skill-${randomUUID()}`,
      role: name,
      background: false,
    };
    this.reportSubagent({ ...activity, type: "started" });
    emit({
      type: "system",
      data: { message: i18n.t("commands.fork", { name }) },
    });
    try {
      const forkHost: SkillForkHost = {
        activateSkill: (skillName, body) => {
          handle.activeSkills.set(skillName, body);
        },
        snapshotParentMessages: (count) => {
          return handle.conv
            .getMessages()
            .slice(-count)
            .map(
              (message) =>
                `[${message.role}] ${contentToText(message.content)}`,
            )
            .join("\n");
        },
        runSubagent: (prompt, signal, context) =>
          spawnSubagent(
            {
              name: skill.meta.name,
              description: skill.meta.description,
              model: skill.meta.model,
            },
            prompt,
            handle.client,
            handle.registry,
            handle.provider,
            handle.cwd,
            undefined,
            (event) => {
              if (
                event.type === "tool_use" ||
                event.type === "tool_result" ||
                event.type === "turn_complete"
              ) {
                this.reportSubagent({ ...activity, ...event });
              }
            },
            undefined,
            context?.permissionChecker?.forCwd(handle.cwd) ??
              handle.checker.forCwd(handle.cwd),
            {
              abortSignal: signal ?? controller.signal,
              background: false,
              onPermissionRequest: this.createPermissionCallback(),
            },
          ),
      };
      const result = await this.session!.runHostOperation(
        async (_runtime, signal) => {
          const input = recordInput({
            text: `/${name}${args ? ` ${args}` : ""}`,
            cwd: handle.cwd,
            sessionId: handle.sessionId,
            source: "sdk",
          });
          const message: Message = {
            role: "user",
            content: input.text,
            userInput: { id: input.id, timestamp: input.timestamp },
          };
          this.session!.sessionManager.append(message);
          handle.conv.appendMessages([message]);
          const output = await runFork(
            skill,
            args,
            forkHost,
            AbortSignal.any([controller.signal, signal]),
          );
          const response: Message = { role: "assistant", content: output };
          this.session!.sessionManager.append(response);
          handle.conv.appendMessages([response]);
          return output;
        },
      );
      this.reportSubagent({
        ...activity,
        type: "finished",
        status: controller.signal.aborted ? "stopped" : "completed",
      });
      emit({ type: "stream_text", data: { text: result } });
      emit({ type: "turn_complete" });
      emit({ type: "loop_complete", data: { stopReason: "end_turn" } });
    } catch (error) {
      this.reportSubagent({
        ...activity,
        type: "finished",
        status: controller.signal.aborted ? "stopped" : "failed",
      });
      const message = error instanceof Error ? error.message : String(error);
      emit({
        type: "error",
        data: { message: i18n.t("commands.forkError", { message }) },
      });
    } finally {
      this.commandController = null;
      this.completeRun(handle);
    }
  }

  private async runCompact(
    handle: AgentRuntime,
    instructions: string,
  ): Promise<void> {
    this.setStreaming(true);
    try {
      await this.session!.compact(instructions);
    } finally {
      this.completeRun(handle);
    }
  }

  private async runResume(handle: AgentRuntime, args: string): Promise<void> {
    const sessions = listSessions(handle.cwd);
    if (sessions.length === 0) {
      emit({
        type: "system",
        data: { message: i18n.t("commands.noSessions") },
      });
      return;
    }
    if (!args) {
      const lines = sessions.slice(0, 20).map((session, index) => {
        const when = session.modTime
          .toISOString()
          .slice(0, 16)
          .replace("T", " ");
        return i18n.t("commands.sessionLine", {
          index: index + 1,
          id: session.id,
          when,
          count: session.messageCount,
          first: session.firstMessage,
        });
      });
      emit({
        type: "system",
        data: {
          message: i18n.t("commands.recent", { lines: lines.join("\n") }),
        },
      });
      return;
    }
    let targetId = args;
    const idx = /^\d+$/.test(targetId) ? Number(targetId) : Number.NaN;
    if (!Number.isNaN(idx) && idx >= 1 && idx <= sessions.length) {
      targetId = sessions[idx - 1]?.id ?? targetId;
    }
    if (!sessions.some((session) => session.id === targetId)) {
      emit({
        type: "system",
        data: { message: i18n.t("commands.missingSession", { id: args }) },
      });
      return;
    }
    await this.resumeSession(targetId);
  }

  private buildMemoryStatus(handle: AgentRuntime, args: string): string {
    if (!handle.memoryEnabled) {
      return i18n.t("commands.disabledMemory");
    }
    const sub = args.trim().split(/\s+/u)[0];
    if (sub === "clear") {
      handle.memoryManager.clear();
      return i18n.t("commands.cleared");
    }
    const memories = handle.memoryManager.getMemories();
    if (memories.length === 0) {
      return i18n.t("commands.noMemories");
    }
    return (
      i18n.t("commands.memories", { count: memories.length }) +
      memories
        .map((m) => `  [${m.type}] ${m.name} — ${m.description}`)
        .join("\n")
    );
  }

  private buildSessionStatus(handle: AgentRuntime): string {
    return [
      i18n.t("commands.mode", { mode: handle.permissionMode }),
      i18n.t("commands.model", { model: handle.provider.model }),
      i18n.t("commands.provider", {
        name: handle.provider.name,
        protocol: handle.provider.protocol,
      }),
      i18n.t("commands.tokens", {
        input: this.lastUsage.inputTokens,
        output: this.lastUsage.outputTokens,
      }),
      i18n.t("commands.tools", { count: handle.registry.listTools().length }),
      i18n.t("commands.memory", {
        value: handle.memoryEnabled
          ? handle.memoryManager.getMemories().length
          : i18n.t("capabilities.disabled"),
      }),
      i18n.t("commands.skillCount", {
        count: handle.skillCatalog?.list().length ?? 0,
      }),
      i18n.t("commands.mcp", {
        count: handle.mcpManager?.connectedServers().length ?? 0,
      }),
      i18n.t("commands.session", { id: handle.sessionId }),
      i18n.t("commands.directory", { path: handle.cwd }),
    ].join("\n");
  }

  // ---------- settings ----------

  async getSettings(): Promise<SettingsSnapshot> {
    const handle = this.handle;
    const config = !handle
      ? loadConfig(undefined, { allowEmptyProviders: true })
      : null;
    const providers = config?.providers ?? this.providers;
    this.providers = providers;
    const current =
      handle?.provider ?? providers[config?.default_provider ?? 0];
    return {
      providers: providers.map((provider) => ({
        name: provider.name,
        protocol: provider.protocol,
        baseUrl: provider.base_url,
        model: provider.model,
      })),
      currentProvider: Math.max(
        0,
        providers.findIndex(
          (provider) => provider.base_url === current?.base_url,
        ),
      ),
      model: current?.model ?? "",
      thinkingLevel: handle
        ? this.currentThinkingLevel(handle)
        : (current?.thinking ?? DEFAULT_THINKING),
      thinkingLevels: handle
        ? this.supportedThinkingLevels(handle)
        : [...THINKING_LEVELS],
      preferences: this.session?.getSettings() ?? {
        values: RuntimePreferencesSchema.parse(config),
        sources: [],
      },
    };
  }

  async listModels(): Promise<ModelListResult> {
    const handle = await this.ensureHandle();
    if (!handle) {
      return { status: "error", models: [], current: "" };
    }
    this.modelListController?.abort();
    const controller = new AbortController();
    this.modelListController = controller;
    const current = handle.provider.model;
    try {
      const models = await discoverModels(
        {
          protocol: handle.provider.protocol,
          base_url: handle.provider.base_url,
          api_key: handle.provider.api_key,
        },
        controller.signal,
      );
      if (controller.signal.aborted) {
        return { status: "loading", models: [], current };
      }
      return {
        status: models.length > 0 ? "ready" : "empty",
        models: models.map((model) => ({
          id: model.id,
          name: model.display_name ?? model.name ?? null,
        })),
        current,
      };
    } catch {
      return { status: "error", models: [], current };
    } finally {
      if (this.modelListController === controller) {
        this.modelListController = null;
      }
    }
  }

  /** Persists the new model to config.yaml and rebuilds the LLM client. */
  async setModel(model: string): Promise<void> {
    this.assertIdle();
    const trimmed = model.trim();
    if (!trimmed) {
      throw new Error(i18n.t("errors.model"));
    }
    if (this.initPromise) {
      await this.initPromise;
    }
    const handle = this.handle;
    if (!handle) {
      const config = loadConfig(undefined, {
        allowEmptyProviders: true,
      });
      const provider = resolveDefaultProvider(
        config.providers,
        config.default_provider,
      );
      persistModel(provider.base_url, trimmed);
      const result = await this.init();
      if (!result.ok) {
        throw new Error(result.error);
      }
      return;
    }
    await this.setModelInternal(handle, trimmed);
  }

  private async setModelInternal(
    handle: AgentRuntime,
    model: string,
  ): Promise<void> {
    await this.session!.setModel(model);
    this.providers = this.providers.map((entry) =>
      entry.base_url === handle.provider.base_url ? { ...entry, model } : entry,
    );
    persistModel(handle.provider.base_url, model);
    this.broadcastUpdatedState(this.handle!);
  }

  async setProvider(index: number): Promise<void> {
    this.assertIdle();
    const config = loadConfig(undefined, { allowEmptyProviders: true });
    const provider = config.providers[index];
    if (!provider) {
      throw new Error(i18n.t("errors.missingProvider"));
    }
    this.providers = config.providers;
    if (!this.session) {
      persistDefaultProvider(index);
      const result = await this.init();
      if (!result.ok) {
        throw new Error(result.error);
      }
      return;
    }
    await this.session.setModel(provider);
    persistDefaultProvider(index);
    this.broadcastUpdatedState(this.handle!);
  }

  async setThinkingLevel(level: string): Promise<void> {
    this.assertIdle();
    const handle = await this.ensureHandle();
    if (!handle || !this.session) {
      throw new Error(i18n.t("errors.noAgent"));
    }
    const effective = this.session.setThinking(level as ThinkingLevel);
    persistThinkingLevel(handle.provider.base_url, effective);
    this.broadcastUpdatedState(this.handle!);
  }

  /** Re-emits init_state so the header badge/model stays in sync. */
  private broadcastUpdatedState(handle: AgentRuntime): void {
    const state = this.buildInitState(handle);
    if (!isDeepStrictEqual(this.publishedInit, state)) {
      this.publishedInit = state;
      emit({ type: "init_state", data: state });
    }
  }

  private broadcastPreferences(): void {
    if (this.session) {
      const settings = this.session.getSettings();
      if (!isDeepStrictEqual(this.publishedPreferences, settings)) {
        this.publishedPreferences = settings;
        emit({ type: "preferences", data: settings });
        const theme = settings.values.theme;
        this.setTheme(theme === "auto" ? "system" : theme);
      }
    }
  }

  async setPreferences(
    input: PreferencesPatch,
    persist = false,
  ): Promise<SettingsSnapshot> {
    const patch = PreferencesPatchSchema.parse(input);
    if (this.session) {
      await this.session.setSettings(patch, { persist });
    } else {
      if (!persist) {
        throw new Error(i18n.t("errors.noProvider"));
      }
      persistPreferences(patch);
    }
    this.broadcastPreferences();
    return this.getSettings();
  }

  async reloadResources(): Promise<void> {
    this.assertIdle();
    if (!this.session) {
      const state = await this.init();
      if (!state.ok) {
        throw new Error(state.error);
      }
      return;
    }
    await this.executeControl({ type: "reload" });
    emit({
      type: "system",
      data: {
        message: i18n.t("commands.reloaded"),
      },
    });
  }

  private resetSessionUi(): void {
    this.subagents.clear();
    this.mcpApps.clear();
    this.pendingPlan = null;
    emit({ type: "plan_approval", data: null });
  }

  private clearWorkflowObserver(): void {
    this.workflowObserver?.off();
    this.workflowObserver = null;
  }

  private async observeWorkflows(handle: AgentRuntime): Promise<void> {
    const service = getWorkflowService(handle.registry);
    if (this.workflowObserver?.service === service) {
      await this.workflowObserver?.ready;
      return;
    }
    this.clearWorkflowObserver();
    if (!service) {
      return;
    }
    const observer = {
      service,
      ready: service.loadPersistedRuns(),
      off: service.store.subscribe(() => {
        emit({ type: "runtime_changed" });
      }),
    };
    this.workflowObserver = observer;
    try {
      await observer.ready;
    } catch (error) {
      if (this.workflowObserver === observer) {
        this.clearWorkflowObserver();
      }
      throw error;
    }
  }

  private assertIdle(): void {
    if (this.streaming || this.session?.isBusy) {
      throw new Error(i18n.t("errors.running"));
    }
  }

  getRuntimeOverview(): RuntimeOverview {
    const handle = this.handle;
    if (!handle) {
      throw new Error(i18n.t("errors.noAgent"));
    }
    const tasks = handle.taskList.list();
    const goal = handle.goalManager?.get();
    return {
      toolCount: handle.registry.listTools().length,
      mcpServerCount: handle.mcpManager?.connectedServers().length ?? 0,
      taskCount: tasks.length,
      completedTasks: tasks.filter((task) => task.status === "completed")
        .length,
      currentTask:
        tasks.find((task) => task.status === "in_progress")?.subject ?? null,
      goal: goal ? { objective: goal.objective, status: goal.status } : null,
    };
  }

  async getRuntime(): Promise<RuntimeSnapshot> {
    const session = this.session;
    const handle = this.handle;
    if (!session || !handle) {
      throw new Error(i18n.t("errors.uninitialized"));
    }
    await this.observeWorkflows(handle);
    if (handle !== this.handle) {
      return this.getRuntime();
    }
    const tools = handle.registry.listTools();
    return {
      tools: tools.map((tool) => tool.name),
      toolDescriptions: Object.fromEntries(
        tools.map((tool) => [tool.name, tool.description]),
      ),
      skills: (handle.skillCatalog?.list() ?? []).map((skill) => ({
        name: skill.name,
        description: skill.description,
      })),
      memories: handle.memoryEnabled
        ? handle.memoryManager.getMemories().map((memory) => ({
            name: memory.name,
            description: memory.description,
            type: memory.type,
            content: memory.content,
          }))
        : [],
      mcpServers: handle.mcpManager?.connectedServers() ?? [],
      tasks: handle.taskList.list(),
      backgroundTasks: handle.backgroundTaskManager.list().map((task) => ({
        id: task.id,
        name: task.name,
        status: task.status,
        kind: task.kind ?? "agent",
        startedAt: task.startedAt,
        output: task.output.slice(-100_000),
      })),
      teammates: handle.teamManager.getAllTeammateStates(),
      subagents: [...this.subagents.values()],
      workflows: session.getWorkflowState(),
      namedWorkflows: handle.cmdRegistry
        .listCommands()
        .filter((command) => command.resource === "workflow")
        .map((command) => command.name)
        .sort(),
      goal: handle.goalManager?.get() ?? null,
      sandbox: {
        enabled: handle.checker.sandboxEnabled,
        autoAllow: handle.checker.sandboxAutoAllow,
      },
      coordinator: handle.enableCoordinatorMode,
      hooks: (handle.hookEngine?.size ?? 0) > 0,
      memoryEnabled: handle.memoryEnabled,
      activeSkills: [...handle.activeSkills.keys()],
      checkpoints: handle.fileHistory.getSnapshots().map((snapshot) => ({
        id: snapshot.id,
        text: snapshot.userText,
        timestamp: snapshot.timestamp,
        files: Object.keys(snapshot.backups).length,
      })),
      permissionMode: handle.permissionMode,
    };
  }

  async runtimeAction(action: RuntimeAction): Promise<void> {
    const handle = this.handle;
    if (!handle) {
      throw new Error(i18n.t("errors.noAgent"));
    }
    await applyRuntimeAction(handle, action, {
      assertIdle: () => {
        this.assertIdle();
      },
      reloadMcp: () => this.reloadResources(),
      reloadSkills: () => this.reloadResources(),
      setSandbox: (mode) => this.runLocalUiCommand(handle, "sandbox", mode),
    });
  }

  async rewind(
    id: string,
    mode: "code_only" | "conversation_only" | "code_and_conversation",
  ): Promise<void> {
    this.assertIdle();
    if (
      !["code_only", "conversation_only", "code_and_conversation"].includes(
        mode,
      )
    ) {
      throw new Error(i18n.t("errors.restoreScope"));
    }
    const handle = await this.ensureHandle();
    if (!handle) {
      throw new Error(i18n.t("errors.noAgent"));
    }
    const snapshot = handle.fileHistory
      .getSnapshots()
      .find((entry) => entry.id === id);
    if (!snapshot) {
      throw new Error(i18n.t("errors.checkpoint"));
    }
    if (mode !== "conversation_only") {
      handle.fileHistory.rewind(snapshot.id);
    }
    if (mode !== "code_only") {
      await handle.stopMemoryTasks();
      await this.session!.navigate(snapshot.entryId);
    }
    emit({ type: "workspace_changed", data: { cwd: this.cwd, paths: null } });
    emit({
      type: "system",
      data: { message: i18n.t("commands.restored") },
    });
  }

  private async executeControl(action: AgentControl): Promise<unknown> {
    const session = this.session;
    if (!session) {
      throw new Error(i18n.t("errors.noAgent"));
    }
    const exclusive = [
      "reload",
      "navigate",
      "fork",
      "clone",
      "compact",
      "cycle_model",
      "revoke_trust",
      "mcp_register",
      "mcp_connect",
      "mcp_reload",
      "mcp_login",
      "mcp_read",
      "mcp_resources",
      "workflow_run",
    ].includes(action.type);
    const ownsStreaming = exclusive && !this.streaming;
    if (ownsStreaming) {
      this.setStreaming(true);
    }
    try {
      const result = await controlAgent(
        session,
        action,
        async (url, submitCallback) => {
          if (!["https:", "http:"].includes(url.protocol)) {
            throw new Error(i18n.t("errors.authUrl"));
          }
          await shell.openExternal(url.href);
          if (
            action.type === "mcp_login" &&
            this.handle?.mcpManager?.getServerConfig(action.server).oauth
              ?.callback?.mode === "headless"
          ) {
            const question = i18n.t("native.callback");
            const answers = await this.createAsker()(
              [
                {
                  question,
                  multiSelect: false,
                  options: [],
                  allowCustomAnswer: true,
                },
              ],
              this.lifetimeController.signal,
            );
            const callback = answers[question]?.trim();
            if (!callback) {
              throw new Error(i18n.t("errors.cancelled"));
            }
            submitCallback(callback);
          }
        },
      );
      if (
        action.type === "reload" &&
        this.session === session &&
        !session.isDisposed
      ) {
        this.providers = loadConfig().providers;
      }
      return result;
    } finally {
      if (this.session === session && !session.isDisposed) {
        if (action.type === "reload") {
          this.mcpApps.clear();
          this.clearWorkflowObserver();
        }
        if (ownsStreaming) {
          this.setStreaming(session.isBusy);
        }
        if (action.type === "metadata" || action.type === "label") {
          this.sessionListRevision++;
          emit({ type: "sessions_changed" });
        }
        this.broadcastPreferences();
        this.broadcastUpdatedState(session.runtime);
        emit({ type: "runtime_changed" });
      }
    }
  }

  // ---------- ipc ----------

  registerIpc(renderer: WebContents): void {
    workspaceRenderer = renderer;
    renderer.once("destroyed", () => {
      if (workspaceRenderer === renderer) {
        workspaceRenderer = undefined;
      }
    });
    const { ipc } = renderer;
    this.terminal.register(ipc, () => this.workspace?.cwd);
    const handle = (
      channel: string,
      listener: Parameters<typeof ipc.handle>[1],
    ): void => {
      ipc.handle(
        channel,
        withIpcLogging(
          this.log,
          channel,
          (event, ...args: unknown[]): unknown => {
            if (event.senderFrame !== event.sender.mainFrame) {
              throw new Error(i18n.t("errors.mainFrame"));
            }
            return listener(event, ...args);
          },
        ),
      );
    };
    const workspace = (): Workspace => {
      if (!this.workspace) {
        throw new Error(i18n.t("errors.noProject"));
      }
      return this.workspace;
    };
    const gitWorkspace = async (): Promise<Workspace> => {
      const current = workspace();
      if (!(await current.isGitRepo()) || current !== this.workspace) {
        throw new Error(i18n.t("errors.git"));
      }
      return current;
    };
    const fileWorkspace = (cwd: string): Workspace => {
      const current = workspace();
      if (current.cwd !== cwd) {
        throw new Error(i18n.t("errors.directory"));
      }
      return current;
    };
    handle("workspace:info", async () => {
      const current = workspace();
      const isGitRepo = await current.refreshGitRepo();
      if (isGitRepo && current === this.workspace) {
        current.start();
      }
      return { cwd: current.cwd, isGitRepo };
    });
    handle("workspace:select-files", async (_event, cwd: string) => {
      const current = fileWorkspace(cwd);
      const selected = await dialog.showOpenDialog({
        title: i18n.t("editor.openFiles"),
        defaultPath: current.cwd,
        properties: ["openFile", "multiSelections"],
      });
      if (selected.canceled || current !== this.workspace) {
        return [];
      }
      const paths = await Promise.all(
        selected.filePaths.map((path) => current.selectedFilePath(path)),
      );
      return [...new Set(paths)];
    });
    handle("workspace:list", async (_event, path?: string) =>
      (await gitWorkspace()).list(path),
    );
    handle("workspace:read", (_event, cwd: string, path: string) =>
      fileWorkspace(cwd).read(path),
    );
    handle(
      "workspace:save",
      (_event, cwd: string, path: string, content: string, revision: string) =>
        fileWorkspace(cwd).save(path, content, revision),
    );
    handle("workspace:snapshot", async () => (await gitWorkspace()).snapshot());
    handle("yukino:agent-state", () => {
      if (!this.session) {
        throw new Error(i18n.t("errors.noAgent"));
      }
      return snapshotAgent(this.session, this.originalQueueText);
    });
    handle("yukino:agent-control", (_event, action: AgentControl) =>
      this.executeControl(action),
    );
    handle(
      "yukino:set-preferences",
      (_event, patch: PreferencesPatch, persist: boolean) =>
        this.setPreferences(patch, persist),
    );
    handle("yukino:reload", () => this.reloadResources());
    handle(
      "yukino:transfer",
      async (
        _event,
        action: "import" | "export" | "diagnostics",
        options?: {
          scope: "active" | "tree";
          format: "jsonl" | "html";
          redact: boolean;
        },
      ) => {
        this.assertIdle();
        if (!this.session) {
          throw new Error(i18n.t("errors.noAgent"));
        }
        if (action === "import") {
          const selected = await dialog.showOpenDialog({
            title: i18n.t("native.import"),
            properties: ["openFile"],
            filters: [
              { name: i18n.t("native.session"), extensions: ["jsonl"] },
            ],
          });
          if (selected.canceled || !selected.filePaths[0]) {
            return false;
          }
          await this.session.importFile(selected.filePaths[0]);
        } else if (action === "export" || action === "diagnostics") {
          const format = action === "diagnostics" ? "json" : options?.format;
          if (!["jsonl", "html", "json"].includes(format ?? "")) {
            throw new Error(i18n.t("errors.exportFormat"));
          }
          const selected = await dialog.showSaveDialog({
            title:
              action === "diagnostics"
                ? i18n.t("session.diagnostics")
                : i18n.t("native.export"),
            defaultPath: `yukino-${this.session.sessionId}.${format}`,
          });
          if (selected.canceled || !selected.filePath) {
            return false;
          }
          if (action === "diagnostics") {
            writeFileSync(selected.filePath, this.session.diagnostics(), {
              mode: 0o600,
            });
          } else {
            await this.session.exportFile(selected.filePath, options!);
          }
        } else {
          throw new Error(i18n.t("errors.transfer"));
        }
        return true;
      },
    );
    handle("yukino:runtime", () => this.getRuntime());
    handle("yukino:runtime-overview", () => this.getRuntimeOverview());
    handle("yukino:runtime-action", (_event, action: RuntimeAction) =>
      this.runtimeAction(action),
    );
    handle(
      "yukino:mcp-app",
      async (_event, appId: string, operation: McpAppOperation) => {
        const handle = await this.ensureHandle();
        if (!handle) {
          throw new Error(i18n.t("errors.noAgent"));
        }
        const request = McpAppRequestSchema.parse({
          ...operation,
          appId,
          requestId: randomUUID(),
        });
        return this.mcpApps.request(
          request,
          handle,
          this.createPermissionCallback(),
          AbortSignal.timeout(10 * 60 * 1000),
        );
      },
    );
    handle(
      "yukino:respond-plan",
      async (
        _event,
        id: string,
        choice: "approve" | "feedback",
        feedback?: string,
      ) => {
        if (this.pendingPlan?.id !== id || !this.planResponse) {
          throw new Error(i18n.t("errors.expired"));
        }
        if (choice === "approve") {
          this.planResponse("approve");
        } else if (choice === "feedback" && feedback?.trim()) {
          this.planResponse({ feedback: feedback.trim() });
        } else {
          throw new Error(i18n.t("errors.plan"));
        }
      },
    );
    handle(
      "yukino:rewind",
      (
        _event,
        id: string,
        mode: "code_only" | "conversation_only" | "code_and_conversation",
      ) => this.rewind(id, mode),
    );
    handle(
      "yukino:permission-mode",
      async (
        _event,
        mode: "default" | "acceptEdits" | "plan" | "bypassPermissions",
      ) => {
        this.assertIdle();
        if (
          !["default", "acceptEdits", "plan", "bypassPermissions"].includes(
            mode,
          )
        ) {
          throw new Error(i18n.t("errors.permission"));
        }
        const handle = await this.ensureHandle();
        if (handle) {
          await this.session!.runHostOperation(async (runtime) => {
            runtime.permissionMode = mode;
          });
          this.broadcastUpdatedState(handle);
        }
      },
    );
    handle("yukino:open-config", async () => {
      const error = await shell.openPath(globalConfigPath());
      if (error) {
        throw new Error(error);
      }
    });
    handle("yukino:open-logs", async () => {
      const error = await shell.openPath(app.getPath("logs"));
      if (error) {
        throw new Error(error);
      }
    });
    handle("yukino:attachments", async () => {
      const result = await dialog.showOpenDialog({
        properties: ["openFile", "multiSelections"],
      });
      const attachments: DraftAttachment[] = [];
      for (const path of result.filePaths) {
        attachments.push(await draftAttachment(path));
      }
      return attachments;
    });
    handle("yukino:paste-image", async () => {
      const id = this.session?.sessionId;
      if (!id) {
        throw new Error(i18n.t("errors.image"));
      }
      for (const item of await clipboard.read()) {
        const format = (["image/png", "image/jpeg"] as const).find((type) =>
          item.types.includes(type),
        );
        if (!format) {
          continue;
        }
        const image = await item.getType(format);
        if (image.size > MAX_CLIPBOARD_IMAGE_BYTES) {
          throw new Error(i18n.t("errors.largeImage"));
        }
        const bytes = Buffer.from(await image.arrayBuffer());
        const path = await storeClipboardImage(
          id,
          format === "image/png"
            ? bytes
            : nativeImage.createFromBuffer(bytes).toPNG(),
        );
        return draftAttachment(path);
      }
      throw new Error(i18n.t("errors.clipboard"));
    });
    handle("yukino:init", ({ sender }) => {
      this.attachRenderer(sender);
      return this.init();
    });
    handle(
      "yukino:send",
      (_event, text: string, delivery?: MessageDelivery, inputId?: string) =>
        this.send(text, delivery, inputId),
    );
    handle("yukino:cancel-queued-message", (_event, id: string) =>
      this.cancelQueuedMessage(id),
    );
    handle("yukino:abort", () => {
      this.abort();
    });
    handle("yukino:new-session", () => this.newSession());
    handle("yukino:list-sessions", () => this.listSessions());
    handle("yukino:resume-session", (_event, sessionId: string, cwd?: string) =>
      this.resumeSession(sessionId, cwd),
    );
    handle("yukino:select-folder", () => this.selectFolder());
    handle(
      "yukino:respond-permission",
      (_event, id: string, response: PermissionResponse) => {
        this.respondPermission(id, response);
      },
    );
    handle(
      "yukino:respond-ask",
      (_event, id: string, answers: Record<string, string>) => {
        this.respondAsk(id, answers);
      },
    );
    handle("yukino:list-commands", () => this.listCommands());
    handle("yukino:run-command", (_event, input: string) =>
      this.runCommand(input),
    );
    handle("yukino:save-provider", async (_event, input: ProviderInput) => {
      this.assertIdle();
      const config = loadConfig(undefined, {
        allowEmptyProviders: true,
      });
      const saved = saveProvider(input, config.providers);
      this.providers = saved.providers;
      const index = saved.providers.findIndex(
        (provider) => provider.base_url === saved.provider.base_url,
      );
      persistDefaultProvider(index);
      if (this.handle) {
        await this.setProvider(index);
      } else {
        await this.init();
      }
    });
    handle("yukino:get-settings", () => this.getSettings());
    handle("yukino:list-models", () => this.listModels());
    handle("yukino:set-provider", (_event, index: number) =>
      this.setProvider(index),
    );
    handle("yukino:set-model", (_event, model: string) => this.setModel(model));
    handle("yukino:set-thinking-level", (_event, level: string) =>
      this.setThinkingLevel(level),
    );
    handle("yukino:get-theme", () => ({
      mode: this.getTheme(),
      dark: nativeTheme.shouldUseDarkColors,
    }));
    handle(
      "yukino:set-theme",
      async (_event, mode: "system" | "light" | "dark") => {
        if (!["system", "light", "dark"].includes(mode)) {
          throw new Error(i18n.t("errors.theme"));
        }
        await this.setPreferences(
          { theme: mode === "system" ? "auto" : mode },
          true,
        );
        this.setTheme(mode);
      },
    );
  }

  async dispose(): Promise<void> {
    this.clearWorkflowObserver();
    this.disposing = true;
    clearTimeout(this.sessionListIdleTimer);
    void this.sessionListWorker?.terminate();
    this.sessionListWorker = null;
    this.lifetimeController.abort();
    for (const id of this.pendingAsks.keys()) {
      this.respondAsk(id, {});
    }
    for (const id of this.pendingPermissions.keys()) {
      this.respondPermission(id, "deny");
    }
    if (this.wakeupTimer) {
      clearInterval(this.wakeupTimer);
    }
    this.wakeupTimer = null;
    if (this.initPromise) {
      await this.initPromise;
    }
    this.abort();
    this.resetSessionUi();
    this.disposeWorkspace();
    for (const id of this.pendingPermissions.keys()) {
      this.respondPermission(id, "deny");
    }
    for (const id of this.pendingAsks.keys()) {
      this.respondAsk(id, {});
    }
    const session = this.session;
    this.session = null;
    await session?.dispose();
  }
}
