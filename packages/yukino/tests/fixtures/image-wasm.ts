import { registerHooks } from "node:module";

const worker = new URL("../../src/images/image-worker.ts", import.meta.url);
const missing = new URL(import.meta.url).searchParams.has("missing");

registerHooks({
  resolve(specifier, context, nextResolve) {
    if (
      specifier.startsWith("@img/sharp-wasm32/") &&
      (missing || context.parentURL !== worker.href)
    ) {
      throw new Error("WASM binding unavailable from this package");
    }
    return nextResolve(specifier, context);
  },
});
