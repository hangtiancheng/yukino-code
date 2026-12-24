import { eq } from "drizzle-orm";

import { mailbox, roster, sharedTaskBoard } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";

export function deleteTeamState(directory: string): void {
  withYukinoDatabase((database) => {
    database.transaction(
      (transaction) => {
        transaction.delete(mailbox).where(eq(mailbox.team, directory)).run();
        transaction
          .delete(sharedTaskBoard)
          .where(eq(sharedTaskBoard.team, directory))
          .run();
        transaction.delete(roster).where(eq(roster.team, directory)).run();
      },
      { behavior: "immediate" },
    );
  });
}
