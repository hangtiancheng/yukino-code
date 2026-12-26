import type { Config } from "prettier";
import type {} from "prettier-plugin-tailwindcss";
export default {
  tailwindStylesheet: "./src/index.css",
  plugins: ["prettier-plugin-tailwindcss"],
} satisfies Config;
