import { and, desc, eq, lte, sql } from "drizzle-orm";
import z from "zod";

import { mailbox } from "@/storage/schema.js";
import type { SqliteDatabase } from "@/storage/sqlite.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";
import {
  MAILBOX_INVALID_MEMBER_NAME_ERROR,
  MAILBOX_UNREADABLE_ERROR,
  MAX_READ_MESSAGES,
  TEAMMATE_NAME_PATTERN,
} from "@/teams/constants.js";

const FileMailMessageSchema = z.object({
  from: z.string(),
  text: z.string(),
  timestamp: z.string(),

  // Read marker: false on delivery, set to true once the message is read or explicitly marked.
  read: z.boolean().optional(),
  // Three fields for structured messages; left empty for plain-text messages.
  // See the constants in constants.ts for type values; requestId correlates responses
  // to their originating requests; approve uses an optional field to distinguish
  // "no response yet" from "explicitly rejected".
  type: z.string().optional(),
  requestId: z.string().optional(),
  approve: z.boolean().optional(),
});

export type FileMailMessage = z.infer<typeof FileMailMessageSchema>;

export class FileMailbox {
  constructor(
    private readonly directory: string,
    private readonly memberName: string,
  ) {
    if (!TEAMMATE_NAME_PATTERN.test(memberName)) {
      throw new Error(MAILBOX_INVALID_MEMBER_NAME_ERROR);
    }
  }

  private use<T>(
    operation: (database: SqliteDatabase) => T,
    create = false,
  ): T | undefined {
    try {
      return withYukinoDatabase(operation, create);
    } catch (error) {
      throw new Error(MAILBOX_UNREADABLE_ERROR, { cause: error });
    }
  }

  async send(
    from: string,
    text: string,
    structured?: FileMailMessage,
  ): Promise<void> {
    this.sendSync(from, text, structured);
    return Promise.resolve();
  }

  sendSync(from: string, text: string, structured?: FileMailMessage): void {
    this.requeue([
      structured ?? { from, text, timestamp: new Date().toISOString() },
    ]);
  }

  receiveSync(): FileMailMessage[] {
    return this.receiveMatchingSync(() => true);
  }

  receiveMatchingSync(
    predicate: (message: FileMailMessage) => boolean,
  ): FileMailMessage[] {
    const unreadMessages = and(
      eq(mailbox.team, this.directory),
      eq(mailbox.recipient, this.memberName),
      eq(mailbox.read, false),
    );
    return (
      this.use((database) => {
        const pending = database
          .select({ seq: mailbox.seq })
          .from(mailbox)
          .where(unreadMessages)
          .limit(1)
          .get();
        if (!pending) {
          return [];
        }
        return database.transaction(
          (transaction) => {
            const readMessages = and(
              eq(mailbox.team, this.directory),
              eq(mailbox.recipient, this.memberName),
              eq(mailbox.read, true),
            );
            const rows = transaction
              .select({ seq: mailbox.seq, payload: mailbox.payload })
              .from(mailbox)
              .where(unreadMessages)
              .orderBy(mailbox.seq)
              .all();
            const markRead = transaction
              .update(mailbox)
              .set({ read: true })
              .where(eq(mailbox.seq, sql.placeholder("seq")))
              .prepare();
            const unread: FileMailMessage[] = [];
            for (const { seq, payload } of rows) {
              const message = FileMailMessageSchema.parse(JSON.parse(payload));
              if (predicate(message)) {
                markRead.run({ seq });
                unread.push({ ...message, read: true });
              }
            }
            if (unread.length) {
              const expired = transaction
                .select({ seq: mailbox.seq })
                .from(mailbox)
                .where(readMessages)
                .orderBy(desc(mailbox.seq))
                .limit(1)
                .offset(MAX_READ_MESSAGES);
              transaction
                .delete(mailbox)
                .where(and(readMessages, lte(mailbox.seq, expired)))
                .run();
            }
            return unread;
          },
          { behavior: "immediate" },
        );
      }) ?? []
    );
  }

  async receive(): Promise<FileMailMessage[]> {
    return Promise.resolve(this.receiveSync());
  }

  requeue(messages: FileMailMessage[]): void {
    if (messages.length === 0) {
      return;
    }
    this.use((database) => {
      database.transaction(
        (transaction) => {
          const insert = transaction
            .insert(mailbox)
            .values({
              team: this.directory,
              recipient: this.memberName,
              payload: sql.placeholder("payload"),
            })
            .prepare();
          for (const message of messages) {
            const payload = JSON.stringify(
              FileMailMessageSchema.parse({ ...message, read: false }),
            );
            insert.run({ payload });
          }
        },
        { behavior: "immediate" },
      );
    }, true);
  }

  unreadCount(): number {
    return (
      this.use((database) =>
        database
          .$count(
            mailbox,
            and(
              eq(mailbox.team, this.directory),
              eq(mailbox.recipient, this.memberName),
              eq(mailbox.read, false),
            ),
          )
          .sync(),
      ) ?? 0
    );
  }
}
