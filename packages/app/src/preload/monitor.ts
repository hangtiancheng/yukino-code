import type { MonitorApi, MonitorSnapshot } from "@shared/monitor";
import { ipcRenderer } from "electron";

let port: MessagePort | undefined;
let snapshot: MonitorSnapshot | undefined;
let onSnapshot: ((value: MonitorSnapshot | undefined) => void) | undefined;
let onStop: (() => void) | undefined;

export function listenForMonitor(isMonitor: boolean): void {
  ipcRenderer.on("monitor:port", (event) => {
    port?.close();
    const [channel] = event.ports;
    port = channel;
    channel.addEventListener("close", () => {
      if (port === channel) {
        port = undefined;
        if (isMonitor) {
          snapshot = undefined;
          onSnapshot?.(undefined);
        }
      }
    });
    if (isMonitor) {
      channel.onmessage = ({ data }: MessageEvent<MonitorSnapshot>) => {
        if (port !== channel) {
          return;
        }
        snapshot = data;
        onSnapshot?.(snapshot);
      };
    } else {
      channel.onmessage = ({ data }: MessageEvent<unknown>) => {
        if (
          port === channel &&
          data === "stop" &&
          snapshot?.status === "working"
        ) {
          onStop?.();
        }
      };
      if (snapshot) {
        channel.postMessage(snapshot);
      }
    }
  });
  window.addEventListener("pagehide", () => port?.close());
}

export const workspaceMonitorApi = {
  openMonitor(): void {
    ipcRenderer.send("monitor:open");
  },
  publishMonitor(value: MonitorSnapshot): void {
    snapshot = value;
    port?.postMessage(value);
  },
  onMonitorStop(callback: () => void): () => void {
    onStop = callback;
    return () => {
      if (onStop === callback) {
        onStop = undefined;
      }
    };
  },
};

export const monitorApi: MonitorApi = {
  subscribe(callback) {
    onSnapshot = callback;
    callback(snapshot);
    return () => {
      if (onSnapshot === callback) {
        onSnapshot = undefined;
      }
    };
  },
  showWorkspace() {
    ipcRenderer.send("monitor:show-workspace");
  },
  stop() {
    port?.postMessage("stop");
  },
  close() {
    window.close();
  },
};
