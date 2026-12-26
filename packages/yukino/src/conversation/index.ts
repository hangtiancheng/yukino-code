import { SYSTEM_REMINDER_OPEN } from "@/conversation/constants.js";
import {
  buildLongTermMemoryReminder,
  buildParentContext,
  wrapSystemReminder,
} from "@/conversation/prompts.js";
import type { UserInput } from "@/history/index.js";
import type { FileOperations } from "@/session/file-operations.js";
import type { ToolArtifact, ToolResultContentBlock } from "@/tools/types.js";
import { contentToText } from "@/utils/index.js";

export * from "@/conversation/at-expand.js";
export * from "@/conversation/constants.js";
export * from "@/conversation/pairing.js";
export * from "@/conversation/prompts.js";
export * from "@/conversation/user-bash.js";

export interface ToolUseBlock {
  toolUseId: string;
  toolName: string;
  arguments: Record<string, unknown>;
  parseError?: string;
  providerItemId?: string;
}

export interface ToolResultBlock {
  toolUseId: string;
  content: string;
  contentBlocks?: ToolResultContentBlock[];
  structuredContent?: Record<string, unknown>;
  rawContent?: unknown[];
  artifact?: ToolArtifact;
  isError: boolean;
}

/**
 * An assistant reasoning block. "thinking" carries the visible summary plus its
 * cryptographic signature; "redacted_thinking" carries opaque encrypted data
 * that must be replayed verbatim and never decoded, logged, or displayed.
 */
export type ThinkingBlock =
  | { type: "thinking"; thinking: string; signature: string }
  | { type: "redacted_thinking"; data: string };

export interface Message {
  role: "user" | "assistant" | "system";
  /** Plain text, or content blocks (text/image) for user messages carrying
   * attachments. Assistant/system content is always plain text in practice. */
  content: string | Record<string, unknown>[];
  thinkingBlocks?: ThinkingBlock[] | undefined;
  toolUses?: ToolUseBlock[] | undefined;
  toolResults?: ToolResultBlock[] | undefined;
  userBash?: UserBashResult;
  userInput?: UserInput;
  fileOperations?: FileOperations;
}

export interface UserBashResult {
  command: string;
  output: string;
  isError: boolean;
  elapsed: number;
  status: "completed" | "failed" | "stopped";
  excludeFromContext: boolean;
}

export class ConversationManager {
  private history: Message[] = [];
  private longTermMemoryInjected = false;
  private baselineTokens = 0;
  private _anchorCount = 0;

  addUserMessage(
    content: string | Record<string, unknown>[],
    userInput?: UserInput,
  ): void {
    this.history.push({
      role: "user",
      content,
      ...(userInput
        ? { userInput: { id: userInput.id, timestamp: userInput.timestamp } }
        : {}),
    });
  }

  addAssistantFull(
    text: string,
    thinking: ThinkingBlock[],
    toolUses: ToolUseBlock[],
  ): void {
    this.history.push({
      role: "assistant",
      content: text,
      thinkingBlocks: thinking.length > 0 ? thinking : undefined,
      toolUses: toolUses.length > 0 ? toolUses : undefined,
    });
  }

  addToolResultsMessage(results: ToolResultBlock[]): void {
    this.history.push({
      role: "user",
      content: "",
      toolResults: results,
    });
  }

  addSystemReminder(content: string): void {
    this.history.push({
      role: "user",
      content: wrapSystemReminder(content),
    });
  }

  private latestSystemReminder(marker: string) {
    const prefix = `${SYSTEM_REMINDER_OPEN}\n${marker}`;
    return this.history.findLast(
      (message) =>
        message.role === "user" &&
        !message.userInput &&
        typeof message.content === "string" &&
        message.content.startsWith(prefix),
    );
  }

  hasSystemReminder(marker: string): boolean {
    return this.latestSystemReminder(marker) !== undefined;
  }

  addSystemReminderIfChanged(marker: string, content: string): void {
    if (
      this.latestSystemReminder(marker)?.content !== wrapSystemReminder(content)
    ) {
      this.addSystemReminder(content);
    }
  }

  /**
   * Check whether a reminder containing `marker` still exists in history.
   *
   * Used to decide whether a "say-once" reminder needs re-injection. Compaction
   * collapses history into a summary, which removes the original reminder; the
   * caller uses this result to re-inject without hooking into the compaction path.
   */
  hasReminderContaining(marker: string): boolean {
    return this.history.some(
      (m) => m.role === "user" && contentToText(m.content).includes(marker),
    );
  }

  injectLongTermMemory(
    instructions: string,
    memories: string,
    skills = "",
  ): void {
    if (this.longTermMemoryInjected) {
      return;
    }
    const today = new Date().toISOString().split("T")[0];
    const wrapped = buildLongTermMemoryReminder(
      instructions,
      memories,
      skills,
      today,
    );
    if (wrapped === null) {
      return;
    }
    this.history.unshift({ role: "user", content: wrapped });
    this.longTermMemoryInjected = true;
  }

  appendMessages(msgs: Message[]): void {
    this.history.push(...msgs);
  }

  fork(): ConversationManager {
    const fork = new ConversationManager();
    fork.history = structuredClone(this.history);
    fork.longTermMemoryInjected = this.longTermMemoryInjected;
    fork.baselineTokens = this.baselineTokens;
    fork._anchorCount = this._anchorCount;
    return fork;
  }

  len(): number {
    return this.history.length;
  }

  truncateTo(index: number): void {
    if (index < 0) {
      index = 0;
    }

    if (index > this.history.length) {
      return;
    }

    this.history = this.history.slice(0, index);
    this.clearUsageAnchor();
    if (index === 0) {
      this.longTermMemoryInjected = false;
    }
  }

  // Empties the conversation in place. Replacing the manager would strand every
  // component that captured the old instance — AgentTool holds one for its fork
  // path — so a reset has to happen behind the same object. Clearing
  // longTermMemoryInjected lets instructions, memories and skills be re-injected,
  // exactly as they are for a brand-new conversation.
  reset(): void {
    this.history = [];
    this.longTermMemoryInjected = false;
    this.clearUsageAnchor();
  }

  lastMessage(role?: Message["role"]): Message | undefined {
    return role
      ? this.history.findLast((message) => message.role === role)
      : this.history.at(-1);
  }

  pendingToolUses(toolName?: string): ToolUseBlock[] {
    const pending = new Map<string, ToolUseBlock>();
    for (const message of this.history) {
      for (const call of message.toolUses ?? []) {
        if (toolName === undefined || toolName === call.toolName) {
          pending.set(call.toolUseId, call);
        }
      }
      for (const result of message.toolResults ?? []) {
        pending.delete(result.toolUseId);
      }
    }
    return [...pending.values()];
  }

  snapshotParentMessages(count: number): string {
    return count > 0 ? buildParentContext(this.history.slice(-count)) : "";
  }

  getMessages(): Message[] {
    return [...this.history];
  }

  // The model-only prefix can appear after a session has already restored its history.
  sessionLength(): number {
    return this.history.length - (this.longTermMemoryInjected ? 1 : 0);
  }

  getSessionMessages(start = 0): Message[] {
    const offset = this.longTermMemoryInjected ? 1 : 0;
    return this.history.slice(offset + Math.max(0, start));
  }

  insertRecoveredToolResult(result: ToolResultBlock): void {
    if (
      this.history.some((message) =>
        message.toolResults?.some(
          (item) => item.toolUseId === result.toolUseId,
        ),
      )
    ) {
      return;
    }
    const index = this.history.findIndex(
      (message) =>
        message.role === "assistant" &&
        message.toolUses?.some((call) => call.toolUseId === result.toolUseId),
    );
    if (index < 0) {
      return;
    }
    const next = this.history[index + 1];
    if (next?.role === "user" && next.toolResults?.length) {
      next.toolResults.push(result);
    } else {
      this.history.splice(index + 1, 0, {
        role: "user",
        content: "",
        toolResults: [result],
      });
    }
    this.clearUsageAnchor();
  }

  // Rebuild the history after a compaction: a summary user message followed by
  // the verbatim recent tail (kept messages, structure preserved —
  // tool_use/tool_result blocks intact). Used by doCompact so recent original
  // messages survive instead of being collapsed into the summary. Ordering:
  // summary first, then kept messages. No assistant ack — the kept tail already starts with an
  // assistant message in most cases, and injecting an artificial ack wastes
  // tokens and confuses the model's sense of conversation flow.
  replaceWithCompacted(
    summaryContent: string,
    messagesToKeep: Message[],
    fileOperations?: FileOperations,
  ): void {
    this.history = [
      {
        role: "user",
        content: summaryContent,
        ...(fileOperations ? { fileOperations } : {}),
      },
      ...messagesToKeep,
    ];
    this.longTermMemoryInjected = false;
    this.clearUsageAnchor();
  }

  recordUsageAnchor(
    input: number,
    output: number,
    cacheRead: number,
    cacheCreation: number,
  ): void {
    const baseline = input + cacheRead + cacheCreation + output;
    if (baseline <= 0) {
      return;
    }
    this.baselineTokens = baseline;
    this._anchorCount = this.history.length;
  }

  clearUsageAnchor(): void {
    this.baselineTokens = 0;
    this._anchorCount = 0;
  }

  usageAnchorState(): { baselineTokens: number; anchorCount: number } | null {
    if (this.baselineTokens <= 0) {
      return null;
    }
    return {
      baselineTokens: this.baselineTokens,
      anchorCount: this._anchorCount,
    };
  }
}
