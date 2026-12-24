import { i18n } from "./i18n";
import type { ClientMessage, WorkspaceRequest, WorkspaceResult } from "#/types";

export type Operation = WorkspaceRequest extends infer T
  ? T extends WorkspaceRequest
    ? Omit<T, "requestId">
    : never
  : never;
export type RequestFile = (
  operation: Operation,
) => Promise<Exclude<WorkspaceResult, { op: "error" }>>;
export type Entry = Extract<WorkspaceResult, { op: "list" }>["entries"][number];

export function workspaceRequests(send: (message: ClientMessage) => boolean) {
  let serial = 0;
  const pending = new Map<string, (result: WorkspaceResult) => void>();
  const request: RequestFile = (operation) =>
    new Promise((resolve, reject) => {
      const requestId = String(++serial);
      const finish = (result: WorkspaceResult) => {
        clearTimeout(timer);
        pending.delete(requestId);
        if (result.op === "error") reject(new Error(result.message));
        else if (result.op !== operation.op)
          reject(new Error(i18n.t("workspace.unexpected")));
        else resolve(result);
      };
      const timer = setTimeout(() => {
        finish({
          op: "error",
          message: i18n.t("workspace.timeout"),
        });
      }, 20000);
      pending.set(requestId, finish);
      if (
        !send({ type: "workspace_request", data: { ...operation, requestId } })
      ) {
        finish({ op: "error", message: i18n.t("workspace.disconnected") });
      }
    });
  return {
    request,
    receive({
      requestId,
      result,
    }: {
      requestId: string;
      result: WorkspaceResult;
    }) {
      pending.get(requestId)?.(result);
    },
    close() {
      for (const finish of pending.values())
        finish({
          op: "error",
          message: i18n.t("workspace.interrupted"),
        });
    },
  };
}
