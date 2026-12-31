import { threadId } from "node:worker_threads";

import sharp from "sharp";

// This event fires when sharp queues the native pipeline, after metadata lookup.
sharp.queue.once("change", () => {
  const channel = new BroadcastChannel(`image-encode-${threadId}`);
  channel.postMessage(true);
  channel.close();
});
