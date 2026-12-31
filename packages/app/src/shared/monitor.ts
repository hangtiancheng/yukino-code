export const monitorArgument = "--yukino-monitor";

export interface MonitorSnapshot {
  project: string;
  model: string;
  status: "ready" | "opening" | "working" | "awaiting" | "disconnected";
  queued: number;
  dark: boolean;
}

export interface MonitorApi {
  subscribe(
    callback: (snapshot: MonitorSnapshot | undefined) => void,
  ): () => void;
  showWorkspace(): void;
  stop(): void;
  close(): void;
}
