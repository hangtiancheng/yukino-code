import nativewind from "nativewind/dist/tailwind/index.js";
import type { Config } from "tailwindcss";

export default {
  content: ["./src/**/*.{ts,tsx}"],
  presets: [nativewind],
  theme: {
    extend: {
      colors: {
        ink: "#101a2a",
        paper: "#f3f6fa",
        accent: "#61dafb",
        ocean: "#036789",
        night: "#0b1220",
        slab: "#172337",
      },
    },
  },
} satisfies Config;
