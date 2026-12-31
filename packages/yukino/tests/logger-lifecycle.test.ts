import { existsSync, readFileSync } from "node:fs";

import { afterEach, expect, it, vi } from "vitest";

import {
  closeLogger,
  initLogger,
  LOG_FILE_EXTENSION,
  LOGS_DIR_NAME,
} from "@/logger/index.js";
import { YUKINO_DATABASE_NAME, yukinoPath } from "@/storage/index.js";

function readLog(sessionId: string): string {
  return readFileSync(
    yukinoPath(LOGS_DIR_NAME, sessionId + LOG_FILE_EXTENSION),
    "utf8",
  );
}

afterEach(() => {
  closeLogger();
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
});

it("writes all entries across logger reinitialization without opening SQLite", () => {
  for (let index = 0; index < 10; index++) {
    const logger = initLogger({
      sessionId: `session-${index}`,
      mode: "terminal",
      skipCleanup: true,
    });
    for (let entry = 0; entry < 20; entry++) {
      logger.warn({ entry, payload: "x".repeat(4096) }, "pending write");
    }
  }
  closeLogger();
  closeLogger();
  for (let index = 0; index < 10; index++) {
    const entries = readLog(`session-${index}`)
      .trimEnd()
      .split("\n")
      .map((line): unknown => JSON.parse(line));
    expect(entries).toEqual(
      Array.from({ length: 20 }, (_, entry): unknown =>
        expect.objectContaining({ entry }),
      ),
    );
  }
  expect(existsSync(yukinoPath(YUKINO_DATABASE_NAME))).toBe(false);
});

it("mirrors development logs to the terminal while writing the same JSONL", () => {
  vi.stubEnv("NODE_ENV", "development");
  const output = vi.spyOn(console, "error").mockImplementation(() => undefined);
  const logger = initLogger({
    sessionId: "development",
    mode: "terminal",
    skipCleanup: true,
  });
  logger.info("below the configured log level");
  logger.warn({ context: "test" }, "development warning");
  const line = readLog("development").trimEnd();
  expect(JSON.parse(line)).toMatchObject({
    context: "test",
    msg: "development warning",
    sessionId: "development",
    mode: "terminal",
  });
  expect(output.mock.calls).toEqual([[line]]);
});
