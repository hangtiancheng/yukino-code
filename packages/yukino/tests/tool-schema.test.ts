import { describe, expect, it } from "vitest";

import {
  assertValidJsonSchema,
  validateAgainstSchema,
} from "@/tools/schema.js";

const draft2020 = {
  $schema: "https://json-schema.org/draft/2020-12/schema",
  type: "object",
  properties: {
    html: { type: "string", minLength: 1, maxLength: 200000 },
    title: { type: "string", minLength: 1, maxLength: 120 },
  },
  required: ["html"],
};

const draft2019 = {
  $schema: "https://json-schema.org/draft/2019-09/schema",
  type: "object",
  properties: { count: { type: "integer", minimum: 0 } },
  required: ["count"],
};

const draft07 = {
  $schema: "http://json-schema.org/draft-07/schema#",
  type: "object",
  properties: { name: { type: "string" } },
  required: ["name"],
};

describe("validateAgainstSchema dialects", () => {
  it("accepts valid arguments under a 2020-12 schema", () => {
    const result = validateAgainstSchema(
      { html: "<!doctype html><title>Counter</title>", title: "Counter" },
      draft2020,
    );
    expect(result.valid).toBe(true);
    expect(result.errors).toEqual([]);
  });

  it("rejects invalid arguments under a 2020-12 schema", () => {
    const result = validateAgainstSchema({ title: "missing html" }, draft2020);
    expect(result.valid).toBe(false);
    expect(result.errors.length).toBeGreaterThan(0);
  });

  it("compiles a 2020-12 schema without a meta-schema resolution error", () => {
    expect(() => {
      assertValidJsonSchema(draft2020);
    }).not.toThrow();
  });

  it("validates a 2019-09 schema", () => {
    expect(validateAgainstSchema({ count: 3 }, draft2019).valid).toBe(true);
    expect(validateAgainstSchema({ count: -1 }, draft2019).valid).toBe(false);
  });

  it("still validates a draft-07 schema", () => {
    expect(validateAgainstSchema({ name: "ok" }, draft07).valid).toBe(true);
    expect(validateAgainstSchema({}, draft07).valid).toBe(false);
  });

  it("validates a schema without an explicit $schema", () => {
    const schema = {
      type: "object",
      properties: { value: { type: "number" } },
      required: ["value"],
    };
    expect(validateAgainstSchema({ value: 1 }, schema).valid).toBe(true);
    expect(validateAgainstSchema({ value: "x" }, schema).valid).toBe(false);
  });
});
