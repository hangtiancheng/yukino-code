import { randomUUID } from "node:crypto";

import {
  methods,
  type AgentContext,
  type SessionUpdate,
  type ToolCall,
} from "@agentclientprotocol/sdk";

import { ACP_TOOL_KINDS } from "@/acp/constants.js";
import { textBlock, toAcpContent } from "@/acp/content.js";
import {
  MAX_TOKENS_RECOVERY_PROMPT,
  MAX_TOKENS_RESUME_PROMPT,
} from "@/agent/prompts.js";
import { SYSTEM_REMINDER_OPEN } from "@/conversation/constants.js";
import type { SessionMessage } from "@/session/records.js";
import { resolveToolPath } from "@/utils/paths.js";

export function sendUpdate(
  client: AgentContext,
  sessionId: string,
  update: SessionUpdate,
): Promise<void> {
  return client.notify(methods.client.session.update, { sessionId, update });
}

export function describeTool(
  toolCallId: string,
  toolName: string,
  args: Record<string, unknown>,
  cwd: string,
): ToolCall {
  const kind = ACP_TOOL_KINDS.get(toolName) ?? "other";
  const path = args.file_path ?? args.path;
  return {
    toolCallId,
    title: toolName,
    kind,
    status: "pending",
    rawInput: args,
    ...(typeof path === "string" &&
    path &&
    (kind === "read" || kind === "edit" || kind === "search")
      ? { locations: [{ path: resolveToolPath(cwd, path) }] }
      : {}),
  };
}

export function toolResult(
  toolCallId: string,
  output: string,
  isError: boolean,
  blocks?: unknown[],
): SessionUpdate {
  const content = blocks ? [...toAcpContent(blocks)] : [];
  return {
    sessionUpdate: "tool_call_update",
    toolCallId,
    status: isError ? "failed" : "completed",
    content: (content.length ? content : [...toAcpContent(output)]).map(
      (item) => ({ type: "content", content: item }),
    ),
    rawOutput: output,
  };
}

export async function replayHistory(
  client: AgentContext,
  sessionId: string,
  cwd: string,
  messages: SessionMessage[],
  signal: AbortSignal,
): Promise<void> {
  const openTools = new Set<string>();
  const send = (update: SessionUpdate) => {
    signal.throwIfAborted();
    return sendUpdate(client, sessionId, update);
  };
  for (const message of messages) {
    if (message.role === "system" || message.type) {
      continue;
    }
    const messageId = message.user_input?.id ?? randomUUID();
    for (const thought of message.thinking_blocks ?? []) {
      if (thought.type === "thinking" && thought.thinking) {
        await send({
          sessionUpdate: "agent_thought_chunk",
          messageId,
          content: textBlock(thought.thinking),
        });
      }
    }
    if (
      message.role === "assistant" ||
      message.user_input ||
      typeof message.content !== "string" ||
      (!message.content.startsWith(SYSTEM_REMINDER_OPEN) &&
        message.content !== MAX_TOKENS_RESUME_PROMPT &&
        message.content !== MAX_TOKENS_RECOVERY_PROMPT)
    ) {
      for (const content of toAcpContent(message.content)) {
        await send({
          sessionUpdate:
            message.role === "user"
              ? "user_message_chunk"
              : "agent_message_chunk",
          messageId,
          content,
        });
      }
    }
    for (const tool of message.tool_uses ?? []) {
      openTools.add(tool.tool_use_id);
      await send({
        sessionUpdate: "tool_call",
        ...describeTool(
          tool.tool_use_id,
          tool.tool_name,
          tool.arguments ?? {},
          cwd,
        ),
      });
    }
    for (const result of message.tool_results ?? []) {
      if (openTools.delete(result.tool_use_id)) {
        await send(
          toolResult(
            result.tool_use_id,
            result.content,
            result.is_error ?? false,
            result.content_blocks,
          ),
        );
      }
    }
  }
  for (const toolCallId of openTools) {
    await send({
      sessionUpdate: "tool_call_update",
      toolCallId,
      status: "failed",
    });
  }
}
