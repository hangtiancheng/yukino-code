import type { Config } from "prettier";
import type {} from "prettier-plugin-tailwindcss";
export default {
  tailwindStylesheet: "./src/renderer/src/assets/main.css",
  plugins: ["prettier-plugin-tailwindcss"],
} satisfies Config;
