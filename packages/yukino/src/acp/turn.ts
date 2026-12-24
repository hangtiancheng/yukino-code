import { randomUUID } from "node:crypto";

import {
  methods,
  RequestError,
  type AgentContext,
  type ContentBlock,
  type PermissionOption,
  type PromptResponse,
  type SessionUpdate,
  type ToolCall,
} from "@agentclientprotocol/sdk";

import { ACP_SESSION_BUSY } from "@/acp/constants.js";
import { textBlock, toPromptInput } from "@/acp/content.js";
import { describeTool, sendUpdate, toolResult } from "@/acp/updates.js";
import {
  SessionBusyError,
  type AgentSession,
  type SessionEvent,
} from "@/sdk/index.js";
import type { PermissionRequestHandler } from "@/tools/types.js";

export class AcpTurn {
  private readonly controller = new AbortController();
  private readonly tools = new Map<string, ToolCall>();
  private readonly permissions = new Set<Promise<unknown>>();
  private updates = Promise.resolve();
  private messageId = randomUUID();
  private thoughtStreamed = false;
  private error?: Error;

  constructor(
    private readonly session: AgentSession,
    private readonly client: AgentContext,
  ) {}

  cancel(): void {
    this.controller.abort();
  }

  private send(update: SessionUpdate): Promise<void> {
    this.updates = this.updates.then(() =>
      sendUpdate(this.client, this.session.sessionId, update),
    );
    void this.updates.catch(() => undefined);
    return this.updates;
  }

  private onEvent(event: SessionEvent): Promise<void> | void {
    switch (event.type) {
      case "stream_text":
        return this.send({
          sessionUpdate: "agent_message_chunk",
          messageId: this.messageId,
          content: textBlock(event.payload.text),
        });
      case "thinking_text":
        this.thoughtStreamed = true;
        return this.send({
          sessionUpdate: "agent_thought_chunk",
          messageId: this.messageId,
          content: textBlock(event.payload.text),
        });
      case "thinking_complete":
        if (!this.thoughtStreamed && event.payload.thinking) {
          return this.send({
            sessionUpdate: "agent_thought_chunk",
            messageId: this.messageId,
            content: textBlock(event.payload.thinking),
          });
        }
        return;
      case "turn_complete":
        this.messageId = randomUUID();
        this.thoughtStreamed = false;
        return;
      case "usage": {
        const { request, contextWindow } = this.session.getStatus();
        if (request?.usageComplete && request.contextTokens !== null) {
          return this.send({
            sessionUpdate: "usage_update",
            used: request.contextTokens,
            size: contextWindow,
          });
        }
        return;
      }
      case "tool_use": {
        const { toolId, toolName, args } = event.payload;
        const tool = describeTool(toolId, toolName, args, this.session.cwd);
        this.tools.set(toolId, tool);
        return this.send({ sessionUpdate: "tool_call", ...tool });
      }
      case "tool_result": {
        const { toolId, output, isError, suspended, contentBlocks } =
          event.payload;
        if (this.tools.delete(toolId)) {
          return this.send(
            toolResult(
              toolId,
              output,
              isError || suspended === true,
              contentBlocks,
            ),
          );
        }
        return;
      }
      case "error":
        this.error = event.payload.error;
        return;
    }
  }

  private askPermission(
    toolCall: ToolCall,
    options: PermissionOption[],
    signal?: AbortSignal,
  ): Promise<string | undefined> {
    const request = this.requestPermission(toolCall, options, signal);
    this.permissions.add(request);
    return request.finally(() => this.permissions.delete(request));
  }

  private async requestPermission(
    toolCall: ToolCall,
    options: PermissionOption[],
    signal?: AbortSignal,
  ): Promise<string | undefined> {
    const abort = signal
      ? AbortSignal.any([this.controller.signal, signal])
      : this.controller.signal;
    if (abort.aborted) {
      return;
    }
    const tracked = this.tools.has(toolCall.toolCallId);
    if (!tracked) {
      this.tools.set(toolCall.toolCallId, toolCall);
      await this.send({ sessionUpdate: "tool_call", ...toolCall });
    }
    await this.updates;
    let optionId: string | undefined;
    try {
      if (!abort.aborted) {
        const { outcome } = await this.client.request(
          methods.client.session.requestPermission,
          { sessionId: this.session.sessionId, toolCall, options },
          { cancellationSignal: abort, stopWaitingOnCancel: true },
        );
        if (
          !abort.aborted &&
          outcome.outcome === "selected" &&
          options.some((option) => option.optionId === outcome.optionId)
        ) {
          optionId = outcome.optionId;
        }
      }
      return optionId;
    } finally {
      if (!tracked) {
        this.tools.delete(toolCall.toolCallId);
        await this.send({
          sessionUpdate: "tool_call_update",
          toolCallId: toolCall.toolCallId,
          status: optionId?.startsWith("allow") ? "completed" : "failed",
        });
      } else if (optionId?.startsWith("allow")) {
        await this.send({
          sessionUpdate: "tool_call_update",
          toolCallId: toolCall.toolCallId,
          status: "in_progress",
        });
      }
    }
  }

  permission: PermissionRequestHandler = async (
    toolName,
    args,
    decision,
    toolId,
    signal,
    source,
  ) => {
    const observed = this.tools.get(toolId);
    const tool = describeTool(
      observed && observed.title !== toolName ? randomUUID() : toolId,
      toolName,
      args,
      source?.cwd ?? this.session.cwd,
    );
    const options: PermissionOption[] = [
      { optionId: "allow", kind: "allow_once", name: "Allow once" },
      { optionId: "deny", kind: "reject_once", name: "Deny" },
    ];
    if (decision.rememberPatterns?.length) {
      options.splice(1, 0, {
        optionId: "allowAlways",
        kind: "allow_always",
        name: `Always allow ${toolName} (${decision.rememberPatterns.join(", ")})`,
      });
    }
    const choice = await this.askPermission(
      { ...tool, title: `${toolName} — ${decision.reason}` },
      options,
      signal,
    );
    return choice === "allow" || choice === "allowAlways" ? choice : "deny";
  };

  async approvePlan(
    plan: string,
    toolCallId?: string,
    signal?: AbortSignal,
  ): Promise<"approve" | "deny"> {
    const choice = await this.askPermission(
      {
        toolCallId: toolCallId ?? randomUUID(),
        title: "Approve Yukino's plan",
        kind: "think",
        content: [{ type: "content", content: textBlock(plan) }],
      },
      [
        { optionId: "allow", name: "Approve plan", kind: "allow_once" },
        { optionId: "deny", name: "Reject plan", kind: "reject_once" },
      ],
      signal,
    );
    return choice === "allow" ? "approve" : "deny";
  }

  async run(
    prompt: ContentBlock[],
    requestSignal: AbortSignal,
  ): Promise<PromptResponse> {
    const input = toPromptInput(prompt);
    const signal = AbortSignal.any([this.controller.signal, requestSignal]);
    if (signal.aborted) {
      return { stopReason: "cancelled" };
    }
    if (this.session.isBusy) {
      throw RequestError.invalidRequest(undefined, ACP_SESSION_BUSY);
    }
    const unsubscribe = this.session.subscribe((event) => this.onEvent(event));
    try {
      const messageId = randomUUID();
      for (const content of prompt) {
        void this.send({
          sessionUpdate: "user_message_chunk",
          messageId,
          content,
        });
      }
      const result = await this.session.prompt(input, { signal });
      if (signal.aborted || result.status === "aborted") {
        return { stopReason: "cancelled" };
      }
      if (result.status === "failed") {
        throw RequestError.internalError(
          undefined,
          this.error?.message ?? result.stopReason,
        );
      }
      switch (result.stopReason) {
        case "budget_limited":
          return { stopReason: "max_tokens" };
        case "max_tokens":
        case "max_turn_requests":
        case "refusal":
          return { stopReason: result.stopReason };
        default:
          return { stopReason: "end_turn" };
      }
    } catch (error) {
      if (signal.aborted) {
        return { stopReason: "cancelled" };
      }
      if (error instanceof SessionBusyError) {
        throw RequestError.invalidRequest(undefined, ACP_SESSION_BUSY);
      }
      throw error;
    } finally {
      unsubscribe();
      this.cancel();
      await Promise.allSettled(this.permissions);
      for (const toolCallId of this.tools.keys()) {
        void this.send({
          sessionUpdate: "tool_call_update",
          toolCallId,
          status: "failed",
        });
      }
      this.tools.clear();
      await this.updates;
    }
  }
}
