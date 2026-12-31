import { expect, it } from "vitest";

import {
  validateTaskDependencies,
  unresolvedTaskDependencies,
} from "@/todo/dependencies.js";

it("checks long dependency chains without recursion or mutation", () => {
  const tasks = Array.from({ length: 15000 }, (_, i) => ({
    id: String(i),
    blocks: i < 14999 ? [String(i + 1)] : [],
    blockedBy: i ? [String(i - 1)] : [],
  }));
  validateTaskDependencies(tasks.values());
  expect(tasks[1].blockedBy).toEqual(["0"]);
  tasks[0].blockedBy.push("14999");
  tasks[14999].blocks.push("0");
  expect(() => {
    validateTaskDependencies(tasks);
  }).toThrow("cycle");
});

it("reports only unfinished and missing blockers in declaration order", () => {
  const task = { id: "4", blocks: [], blockedBy: ["2", "1", "3"] };
  const tasks = new Map([
    ["1", { status: "completed" }],
    ["3", { status: "cancelled" }],
  ]);
  expect(unresolvedTaskDependencies(task, tasks)).toEqual(["2", "3"]);
});

it("rejects duplicate, missing and nonreciprocal edges on wide boards", () => {
  const ids = Array.from({ length: 5000 }, (_, i) => String(i));
  const root = { id: "root", blocks: ids, blockedBy: [] };
  const others = ids.map((id) => ({ id, blocks: [], blockedBy: ["root"] }));
  validateTaskDependencies([root, ...others]);
  expect(() => {
    validateTaskDependencies([root, ...others.slice(1)]);
  }).toThrow("Unknown dependency");
  others[0].blockedBy = [];
  expect(() => {
    validateTaskDependencies([root, ...others]);
  }).toThrow("Inconsistent dependency");
  ids.push("0");
  expect(() => {
    validateTaskDependencies([root, ...others]);
  }).toThrow("Duplicate dependencies");
});
