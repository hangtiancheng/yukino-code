"use dom";

import { McpAppView } from "#/components/mcp-app";
import { McpAppContext } from "#/lib/mcp-app-context";
import type { AppOperation } from "#/lib/mcp-app-requests";
import type { McpApp } from "@/mcp/apps";
import { useCallback, useState } from "react";

interface Props {
  appId: string;
  app: McpApp;
  theme: "light" | "dark";
  request: (operation: AppOperation) => Promise<unknown>;
  sendMessage: (text: string) => Promise<boolean>;
  openLink: (url: string) => Promise<void>;
  dom?: import("expo/dom").DOMProps;
}

export default function AppFrame(props: Props) {
  const [actions] = useState(props);
  const request = useCallback(
    (_id: string, operation: AppOperation) => actions.request(operation),
    [actions],
  );
  const sendMessage = useCallback(
    (text: string) => actions.sendMessage(text),
    [actions],
  );
  const openLink = useCallback(
    (url: string) => actions.openLink(url),
    [actions],
  );
  const { appId, theme } = props;
  return (
    <McpAppContext.Provider value={{ theme, request, sendMessage, openLink }}>
      <style>{`body{margin:0;color:${theme === "dark" ? "#e2e8f0" : "#101a2a"};font:14px system-ui}section{min-width:0;width:100%}iframe{display:block;width:100%;border:0}.hidden{display:none}button{margin-left:12px;padding:10px}`}</style>
      <McpAppView appId={appId} app={actions.app} />
    </McpAppContext.Provider>
  );
}
