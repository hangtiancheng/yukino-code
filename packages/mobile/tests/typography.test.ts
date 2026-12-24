import { expect, it } from "vitest";
import { fallbackMono } from "~/lib/typography";

it("uses the first available iOS monospace family in preference order", () => {
  expect(fallbackMono(true, ["Monaco", "Menlo", "SF Mono"])).toBe("SF Mono");
  expect(fallbackMono(true, ["Monaco", "Menlo"])).toBe("Menlo");
  expect(fallbackMono(true, ["Monaco"])).toBe("Monaco");
  expect(fallbackMono(true, [])).toBe("ui-monospace");
  expect(fallbackMono(false, [])).toBe("monospace");
});
