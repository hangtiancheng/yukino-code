import { lstatSync } from "node:fs";

import { eq } from "drizzle-orm";
import { z } from "zod";

import { PROJECT_ID_RE, UNSAFE_TRUST_PATH_ERROR } from "@/project/constants.js";
import { YUKINO_DATABASE_NAME, yukinoPath } from "@/storage/index.js";
import { trustGrants } from "@/storage/schema.js";
import { withYukinoDatabase } from "@/storage/sqlite.js";

const TrustRecordSchema = z.strictObject({
  cwd: z.string(),
  identity: z.string().regex(PROJECT_ID_RE),
  fingerprint: z.string().regex(PROJECT_ID_RE),
});
type TrustRecord = z.infer<typeof TrustRecordSchema>;

function trustPath(identity: string): string {
  if (!PROJECT_ID_RE.test(identity)) {
    throw new Error(UNSAFE_TRUST_PATH_ERROR);
  }
  return yukinoPath(YUKINO_DATABASE_NAME);
}

function validateStorage(path: string): void {
  const root = lstatSync(yukinoPath(), { throwIfNoEntry: false });
  if (root && !root.isDirectory()) {
    throw new Error(UNSAFE_TRUST_PATH_ERROR);
  }
  const stat = lstatSync(path, { throwIfNoEntry: false });
  if (
    stat &&
    (stat.isSymbolicLink() ||
      !stat.isFile() ||
      (stat.mode & 0o077) !== 0 ||
      stat.nlink !== 1)
  ) {
    throw new Error(UNSAFE_TRUST_PATH_ERROR);
  }
}

export function readProjectTrust(identity: string): TrustRecord | undefined {
  const path = trustPath(identity);
  validateStorage(path);
  return withYukinoDatabase((database) => {
    const grant = database
      .select()
      .from(trustGrants)
      .where(eq(trustGrants.identity, identity))
      .get();
    return TrustRecordSchema.safeParse(grant).data;
  });
}

export function writeProjectTrust(
  cwd: string,
  identity: string,
  fingerprint: string,
): void {
  const path = trustPath(identity);
  validateStorage(path);
  const grant = TrustRecordSchema.parse({ cwd, identity, fingerprint });
  withYukinoDatabase((database) => {
    database
      .insert(trustGrants)
      .values(grant)
      .onConflictDoUpdate({
        target: trustGrants.identity,
        set: { cwd: grant.cwd, fingerprint: grant.fingerprint },
      })
      .run();
  }, true);
}

export function removeProjectTrust(identity: string): void {
  const path = trustPath(identity);
  validateStorage(path);
  withYukinoDatabase((database) => {
    database
      .delete(trustGrants)
      .where(eq(trustGrants.identity, identity))
      .run();
  });
}
