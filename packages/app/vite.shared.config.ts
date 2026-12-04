import { fileURLToPath } from "node:url";

export const sharedAlias = {
  "@shared": fileURLToPath(new URL("src/shared", import.meta.url)),
};
