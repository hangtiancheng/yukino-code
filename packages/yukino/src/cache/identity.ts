import { createHash } from "node:crypto";

import { CACHE_IDENTITY_FIELDS } from "@/cache/constants.js";
import { stableStringify } from "@/utils/json.js";

export interface CacheIdentityInput {
  provider: string;
  endpoint: string;
  model: string;
  system: string;
  tools: unknown;
  project: string;
  branch: string;
}

export function createCacheIdentity(input: CacheIdentityInput): string {
  return createHash("sha256")
    .update(stableStringify(input) ?? "")
    .digest("hex");
}

export class CacheIdentityTracker {
  private input?: CacheIdentityInput;
  private identity?: string;
  update(input: CacheIdentityInput): {
    identity: string;
    invalidationReasons: string[];
  } {
    const snapshot = { ...input, tools: stableStringify(input.tools) };
    const invalidationReasons = this.input
      ? CACHE_IDENTITY_FIELDS.filter(
          (key) => this.input?.[key] !== snapshot[key],
        )
      : ["initial"];
    if (invalidationReasons.length || this.identity === undefined) {
      this.identity = createCacheIdentity(input);
      this.input = snapshot;
    }
    return { identity: this.identity, invalidationReasons };
  }
  invalidate(reason: string): {
    identity?: string;
    invalidationReasons: string[];
  } {
    const identity = this.identity;
    this.input = undefined;
    this.identity = undefined;
    return { identity, invalidationReasons: [reason] };
  }
}
