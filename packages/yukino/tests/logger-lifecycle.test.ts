import { eq } from "drizzle-orm";
import { expect, it } from "vitest";

import { closeLogger, initLogger } from "@/logger/index.js";
import { yukinoPath } from "@/storage/index.js";
import { logEntries } from "@/storage/schema.js";
import { withPrivateDatabase } from "@/storage/sqlite.js";

it("commits all log entries across logger reinitialization", () => {
  try {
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
      const entries = withPrivateDatabase(
        yukinoPath("yukino.sqlite"),
        (database) =>
          database
            .select({ payload: logEntries.payload })
            .from(logEntries)
            .where(eq(logEntries.sessionId, `session-${index}`))
            .orderBy(logEntries.seq)
            .all()
            .map(({ payload }): unknown => JSON.parse(payload)),
      );
      expect(entries).toEqual(
        Array.from({ length: 20 }, (_, entry): unknown =>
          expect.objectContaining({ entry }),
        ),
      );
    }
  } finally {
    closeLogger();
  }
});
