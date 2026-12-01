import { fileURLToPath } from "node:url";

export const alias = {
  "@main": fileURLToPath(new URL("src/main", import.meta.url)),
  "@preload": fileURLToPath(new URL("src/preload", import.meta.url)),
  "@renderer": fileURLToPath(new URL("src/renderer/src", import.meta.url)),
  "@shared": fileURLToPath(new URL("src/shared", import.meta.url)),
};
