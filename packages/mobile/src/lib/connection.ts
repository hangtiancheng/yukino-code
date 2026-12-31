import { useTranslation } from "react-i18next";
import { i18n } from "./i18n";
import type { RequestApp } from "#/lib/mcp-app-requests";
import type { RequestFile } from "./workspace";
import { useCallback, useEffect, useRef, useState } from "react";
import { useChat, type ClientMessage } from "./chat";
import { parseInvite, type Endpoint } from "./endpoint";
import { harness, type Target } from "./target";
import { connectRemote } from "./transport";

export type Send = (message: ClientMessage) => boolean;

export function useConnection(target: Target) {
  const chat = useChat();
  const { dispatchMessage, setConnection } = chat;
  const connection = useRef<ReturnType<typeof connectRemote> | null>(null);
  const { t } = useTranslation();
  const [failed, setFailed] = useState(false);
  const [attempt, retry] = useState(0);
  useEffect(() => {
    let closed = false;
    async function start() {
      setFailed(false);
      setConnection("connecting");
      let endpoint: Endpoint;
      if (target.kind === "cloud") endpoint = target.endpoint;
      else {
        if (!harness?.available) {
          setFailed(true);
          return;
        }
        endpoint = parseInvite(await harness.start());
      }
      if (closed) return;
      connection.current = connectRemote(
        endpoint,
        dispatchMessage,
        setConnection,
      );
    }
    void start().catch(() => {
      if (!closed) setFailed(true);
    });
    return () => {
      closed = true;
      connection.current?.close();
      connection.current = null;
      if (target.kind === "local") void harness?.stop().catch(() => undefined);
    };
  }, [target, attempt, dispatchMessage, setConnection]);
  const send = useCallback<Send>(
    (message) => connection.current?.send(message) ?? false,
    [],
  );
  const requestFile = useCallback<RequestFile>(async (operation) => {
    if (!connection.current) throw new Error(i18n.t("workspace.disconnected"));
    return connection.current.requestFile(operation);
  }, []);
  const requestApp = useCallback<RequestApp>(async (id, operation) => {
    if (!connection.current) throw new Error(i18n.t("workspace.disconnected"));
    return connection.current.requestApp(id, operation);
  }, []);
  return {
    requestFile,
    requestApp,
    chat,
    send,
    error:
      chat.state.connection === "unauthorized"
        ? t("workspace.expired")
        : failed
          ? t(
              target.kind === "local"
                ? "workspace.localFailed"
                : "workspace.remoteFailed",
            )
          : "",
    reconnect: () => {
      retry((n) => n + 1);
    },
  };
}
