import { expect, it } from "vitest";

import { sessionConfig } from "@/acp/session-config.js";

function model(base_url: string, name = "default") {
  return {
    name,
    base_url,
    model: "test",
    protocol: "anthropic" as const,
    thinking: undefined,
    reasoning: undefined,
    context_window: undefined,
    max_output_tokens: undefined,
  };
}

it("numbers colliding model labels after inserting a missing current provider", () => {
  const models = [model("a"), model("b", "other"), model("c")];
  const options = (current: string) =>
    sessionConfig({
      getModel: () => model(current),
      getAvailableModels: () => models,
    })[0];
  const missing = options("d");
  expect(missing).toMatchObject({
    options: [
      { name: "test (default) [1]", value: missing.currentValue },
      { name: "test (default) [2]" },
      { name: "test (other)" },
      { name: "test (default) [4]" },
    ],
  });
  const present = options("c");
  expect(present).toMatchObject({
    options: [
      { name: "test (default) [1]" },
      { name: "test (other)" },
      { name: "test (default) [3]", value: present.currentValue },
    ],
  });
  expect(present.currentValue).not.toEqual(missing.currentValue);
});
