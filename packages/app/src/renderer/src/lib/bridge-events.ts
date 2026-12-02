import type { BridgeEvent } from "@shared/ipc-types";

const listeners = new Set<(event: BridgeEvent) => void>();
let unsubscribe: (() => void) | undefined;

export function subscribeBridgeEvents(
  listener: (event: BridgeEvent) => void,
): () => void {
  listeners.add(listener);
  unsubscribe ??= window.electronApi.onEvent((event) => {
    for (const notify of listeners) {
      notify(event);
    }
  });
  return () => {
    listeners.delete(listener);
    if (listeners.size === 0) {
      unsubscribe?.();
      unsubscribe = undefined;
    }
  };
}
