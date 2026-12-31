import { addAbortListener } from "node:events";
import { realpath, stat } from "node:fs/promises";
import { isAbsolute, resolve } from "node:path";
import { isDeepStrictEqual } from "node:util";

import {
  agent,
  methods,
  PROTOCOL_VERSION,
  RequestError,
  type AgentRequestContext,
  type InitializeResponse,
  type ListSessionsRequest,
  type LoadSessionRequest,
  type McpServer,
  type NewSessionRequest,
  type PromptResponse,
} from "@agentclientprotocol/sdk";

import {
  ACP_AGENT_INFO,
  ACP_DISK_RESTORE_DISABLED,
  ACP_MEMORY_MCP_CHANGE,
  ACP_SESSION_BUSY,
  ACP_SESSION_PAGE_SIZE,
} from "@/acp/constants.js";
import { sessionMcpServers } from "@/acp/mcp.js";
import { sessionConfig, setSessionConfig } from "@/acp/session-config.js";
import { AcpTurn } from "@/acp/turn.js";
import { replayHistory } from "@/acp/updates.js";
import { prepareInvocationSession } from "@/bootstrap/headless.js";
import { version } from "@/bootstrap/version.js";
import type { InvocationOptions } from "@/cli.js";
import { createAgentSession, type AgentSession } from "@/index.js";
import { SESSION_NOT_FOUND } from "@/session/constants.js";
import { listAllSessions, listProjectSessions } from "@/session/index.js";
import { SessionManager } from "@/session/manager.js";
import { SESSION_ID_RE } from "@/storage/constants.js";
import { canonicalPath } from "@/utils/paths.js";

interface ActiveSession {
  session: AgentSession;
  manager: SessionManager;
  mcpServers: McpServer[];
  prompt?: { turn: AcpTurn; completion: Promise<PromptResponse> };
  closing?: Promise<void>;
}

function absoluteCwd(cwd: string): string {
  if (!isAbsolute(cwd)) {
    throw RequestError.invalidParams({ cwd }, "cwd must be an absolute path");
  }
  return canonicalPath(cwd);
}

export class AcpAgent {
  private readonly sessions = new Map<string, ActiveSession>();
  private readonly loading = new Set<string>();
  private readonly pending = new Set<Promise<unknown>>();
  private readonly lifetime = new AbortController();
  private readonly launchCwd: string;

  constructor(private readonly options: InvocationOptions) {
    this.launchCwd = canonicalPath(resolve(options.cwd ?? process.cwd()));
  }

  createApp() {
    const session = methods.agent.session;
    return agent({ name: ACP_AGENT_INFO.name })
      .onRequest(methods.agent.initialize, (): InitializeResponse => ({
        protocolVersion: PROTOCOL_VERSION,
        agentInfo: { ...ACP_AGENT_INFO, version },
        authMethods: [],
        agentCapabilities: {
          loadSession: true,
          promptCapabilities: { image: true, embeddedContext: true },
          mcpCapabilities: { http: true },
          sessionCapabilities: { list: {}, resume: {}, close: {} },
        },
      }))
      .onRequest(methods.agent.authenticate, ({ params }) => {
        throw RequestError.invalidParams(
          { methodId: params.methodId },
          "No ACP authentication method is configured",
        );
      })
      .onRequest(session.new, (ctx) => this.track(this.newSession(ctx)))
      .onRequest(session.load, (ctx) =>
        this.track(this.restoreSession(ctx, true)),
      )
      .onRequest(session.resume, (ctx) =>
        this.track(this.restoreSession(ctx, false)),
      )
      .onRequest(session.list, ({ params }) => this.list(params))
      .onRequest(session.close, ({ params }) => {
        if (this.loading.has(params.sessionId)) {
          throw RequestError.invalidRequest(
            { sessionId: params.sessionId },
            ACP_SESSION_BUSY,
          );
        }
        return this.closeSession(params.sessionId);
      })
      .onRequest(session.prompt, ({ client, params, signal }) => {
        const active = this.idleSession(params.sessionId);
        const turn = new AcpTurn(active.session, client);
        const completion = turn.run(params.prompt, signal).finally(() => {
          delete active.prompt;
        });
        active.prompt = { turn, completion };
        return completion;
      })
      .onRequest(session.setConfigOption, async ({ params }) => {
        const { session: active } = this.idleSession(params.sessionId);
        await setSessionConfig(active, params);
        return { configOptions: sessionConfig(active) };
      })
      .onNotification(session.cancel, ({ params }) => {
        this.sessions.get(params.sessionId)?.prompt?.turn.cancel();
      });
  }

  private track<T>(work: Promise<T>): Promise<T> {
    this.pending.add(work);
    return work.finally(() => this.pending.delete(work));
  }

  private idleSession(sessionId: string): ActiveSession {
    const active = this.sessions.get(sessionId);
    if (
      this.loading.has(sessionId) ||
      active?.prompt ||
      active?.session.isBusy
    ) {
      throw RequestError.invalidRequest({ sessionId }, ACP_SESSION_BUSY);
    }
    if (!active || active.closing) {
      throw RequestError.sessionNotFound(sessionId);
    }
    return active;
  }

  private async newSession(ctx: AgentRequestContext<NewSessionRequest>) {
    const active = await this.createSession(ctx.params, ctx.signal);
    return {
      sessionId: active.session.sessionId,
      configOptions: sessionConfig(active.session),
    };
  }

  private async restoreSession(
    ctx: AgentRequestContext<
      Omit<LoadSessionRequest, "mcpServers"> & { mcpServers?: McpServer[] }
    >,
    replay: boolean,
  ) {
    const { params, client, signal } = ctx;
    const { sessionId } = params;
    if (!SESSION_ID_RE.test(sessionId) || sessionId.length > 128) {
      throw RequestError.invalidParams({ sessionId }, "Invalid session ID");
    }
    const cwd = absoluteCwd(params.cwd);
    this.validateSetup(params);
    let active = this.sessions.has(sessionId)
      ? this.idleSession(sessionId)
      : undefined;
    if (this.loading.has(sessionId)) {
      throw RequestError.invalidRequest({ sessionId }, ACP_SESSION_BUSY);
    }
    if (!active && this.options.persist === false) {
      throw RequestError.invalidParams(
        { sessionId },
        ACP_DISK_RESTORE_DISABLED,
      );
    }
    this.loading.add(sessionId);
    try {
      if (active && active.session.cwd !== cwd) {
        throw RequestError.sessionNotFound(sessionId);
      }
      const mcpServers = params.mcpServers ?? active?.mcpServers ?? [];
      sessionMcpServers(mcpServers, cwd);
      if (active && !isDeepStrictEqual(active.mcpServers, mcpServers)) {
        if (!active.manager.persistent) {
          throw RequestError.invalidParams(
            { sessionId },
            ACP_MEMORY_MCP_CHANGE,
          );
        }
        await this.closeSession(sessionId);
        active = undefined;
      } else if (active?.manager.persistent) {
        const manager = SessionManager.open(cwd, sessionId);
        await active.session.switchSession(manager, { signal });
        active.manager = manager;
      }
      active ??= await this.createSession(
        { ...params, cwd, mcpServers },
        signal,
        sessionId,
      );
      if (replay) {
        await replayHistory(
          client,
          sessionId,
          cwd,
          active.manager.getTranscript(),
          signal,
        );
      }
      return { configOptions: sessionConfig(active.session) };
    } finally {
      this.loading.delete(sessionId);
    }
  }

  private validateSetup(
    params: NewSessionRequest | Omit<LoadSessionRequest, "mcpServers">,
  ): void {
    if (params.additionalDirectories?.length || params.systemPrompt) {
      throw RequestError.invalidParams(
        undefined,
        "Additional workspace roots and client system prompts are unsupported",
      );
    }
  }

  private async createSession(
    params: NewSessionRequest,
    requestSignal: AbortSignal,
    sessionId?: string,
  ): Promise<ActiveSession> {
    this.validateSetup(params);
    const signal = AbortSignal.any([requestSignal, this.lifetime.signal]);
    signal.throwIfAborted();
    const requestedCwd = absoluteCwd(params.cwd);
    const cwd = await realpath(requestedCwd).catch(() => undefined);
    if (!cwd || !(await stat(cwd)).isDirectory()) {
      throw RequestError.invalidParams(
        { cwd: params.cwd },
        "cwd must be an existing directory",
      );
    }
    const clientServers = sessionMcpServers(params.mcpServers, cwd);
    signal.throwIfAborted();
    const invocation = await prepareInvocationSession({
      ...this.options,
      cwd,
      config: this.options.config
        ? resolve(this.launchCwd, this.options.config)
        : undefined,
      continue: false,
      sessionId,
      name: sessionId ? undefined : this.options.name,
      trustProject: this.options.trustProject && cwd === this.launchCwd,
    }).catch((error: unknown) => {
      if (
        sessionId &&
        error instanceof Error &&
        error.message === SESSION_NOT_FOUND
      ) {
        throw RequestError.sessionNotFound(sessionId);
      }
      throw error;
    });
    signal.throwIfAborted();
    const mcpServers = new Map(
      invocation.config.mcp_servers.map((server) => [server.name, server]),
    );
    for (const server of clientServers) {
      mcpServers.set(server.name, server);
    }

    const controller = new AbortController();
    const abort = addAbortListener(signal, () => {
      controller.abort(signal.reason);
    });
    const id = invocation.sessionManager.id;
    try {
      const session = await createAgentSession({
        ...invocation,
        inputSource: "acp",
        mcpServers: [...mcpServers.values()],
        signal: controller.signal,
        onPermissionRequest: (...args) =>
          this.sessions.get(id)?.prompt?.turn.permission(...args) ??
          Promise.resolve("deny"),
        planApproval: ({ plan, toolCallId, signal }) =>
          this.sessions
            .get(id)
            ?.prompt?.turn.approvePlan(plan, toolCallId, signal) ??
          Promise.resolve("deny"),
      });
      if (signal.aborted) {
        await session.dispose();
        signal.throwIfAborted();
      }
      const active = {
        session,
        manager: session.sessionManager,
        mcpServers: params.mcpServers,
      };
      this.sessions.set(id, active);
      return active;
    } finally {
      abort[Symbol.dispose]();
    }
  }

  private list({ cwd, cursor }: ListSessionsRequest) {
    const sessions = (
      cwd == null ? listAllSessions() : listProjectSessions(absoluteCwd(cwd))
    ).filter((entry) => !entry.error);
    const start = cursor == null ? 0 : Number(cursor);
    if (
      cursor != null &&
      (!Number.isSafeInteger(start) ||
        String(start) !== cursor ||
        start < 1 ||
        start >= sessions.length)
    ) {
      throw RequestError.invalidParams(
        { cursor },
        "Invalid session list cursor",
      );
    }
    const end = start + ACP_SESSION_PAGE_SIZE;
    return {
      sessions: sessions.slice(start, end).map((entry) => ({
        sessionId: entry.id,
        cwd: entry.cwd,
        title: entry.metadata.name || entry.firstMessage || undefined,
        updatedAt: entry.modTime.toISOString(),
      })),
      ...(end < sessions.length ? { nextCursor: String(end) } : {}),
    };
  }

  private async closeSession(sessionId: string): Promise<void> {
    const active = this.sessions.get(sessionId);
    if (!active) {
      return;
    }
    active.closing ??= (async () => {
      const prompt = active.prompt;
      prompt?.turn.cancel();
      await Promise.allSettled([prompt?.completion]);
      try {
        await active.session.dispose();
      } finally {
        this.sessions.delete(sessionId);
      }
    })();
    await active.closing;
  }

  async dispose(): Promise<void> {
    this.lifetime.abort();
    await Promise.allSettled(this.pending);
    await Promise.allSettled(
      [...this.sessions.keys()].map((id) => this.closeSession(id)),
    );
  }
}
