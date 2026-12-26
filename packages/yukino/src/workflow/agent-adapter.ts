import type { HostHandle } from "@/workflow/ports.js";
import type {
  AgentProgressUpdate,
  AgentRunParams,
  AgentRunResult,
} from "@/workflow/types.js";

export interface AgentAdapterCapabilities {
  structuredOutput: boolean;

  tools?: boolean;

  stream?: boolean;
}

export interface AgentAdapterContext {
  host: HostHandle;

  signal: AbortSignal;

  runId: string;

  agentId: number;

  onProgress?: (update: AgentProgressUpdate) => void;
}

export interface AgentAdapter {
  readonly id: string;

  readonly capabilities: AgentAdapterCapabilities;

  run(
    params: AgentRunParams,
    ctx: AgentAdapterContext,
  ): Promise<AgentRunResult>;
}
