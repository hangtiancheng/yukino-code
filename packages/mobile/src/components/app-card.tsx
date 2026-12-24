import { useTranslation } from "react-i18next";
import type { RequestApp } from "#/lib/mcp-app-requests";
import { McpAppRequestSchema, type McpApp } from "@/mcp/apps";
import { PanelsTopLeft } from "lucide-react-native";
import { memo, useState } from "react";
import { Linking, useColorScheme, View } from "react-native";
import { useConfirmation } from "~/lib/confirmation";
import { DialogModal } from "./modal";
import type { Send } from "~/lib/connection";
import AppFrame from "./mcp-app";
import { panel } from "./theme";
import { Button } from "./ui";

interface AppProps {
  app: McpApp;
  appId: string;
  requestApp: RequestApp;
  send: Send;
}

export const AppCard = memo(function AppCard({
  online,
  ...props
}: AppProps & { online: boolean }) {
  const { t } = useTranslation();
  const [open, setOpen] = useState(false);

  return (
    <View className={`${panel} overflow-hidden p-2`}>
      <Button
        testID={`app-toggle-${props.appId}`}
        icon={PanelsTopLeft}
        disabled={!online && !open}
        label={
          open ? t("apps.close") : t("apps.open", { tool: props.app.toolName })
        }
        onPress={() => {
          setOpen(!open);
        }}
      />
      {open && online && <OpenApp {...props} />}
    </View>
  );
});

function OpenApp({ app, appId, requestApp, send }: AppProps) {
  const { t } = useTranslation();
  const theme = useColorScheme() ?? "light";
  const { confirmation, confirm } = useConfirmation();
  return (
    <>
      <AppFrame
        app={app}
        appId={appId}
        theme={theme}
        dom={{ matchContents: true, scrollEnabled: false }}
        request={async (operation) => {
          const parsed = McpAppRequestSchema.parse({
            ...operation,
            appId,
            requestId: "",
          });
          return requestApp(appId, parsed);
        }}
        sendMessage={async (text) => {
          if (typeof text !== "string" || !text.trim()) return false;
          const choice = await confirm({
            testID: "app-send",
            title: t("apps.send"),
            message: text,
            action: t("common.send"),
          });
          return (
            choice === "confirm" &&
            send({ type: "user_message", data: { content: text } })
          );
        }}
        openLink={async (url) => {
          if (typeof url !== "string" || !/^https?:\/\//i.test(url))
            throw new Error(t("apps.unsupported"));
          const choice = await confirm({
            testID: "app-link",
            title: t("apps.external"),
            message: url,
            action: t("common.open"),
          });
          if (choice === "confirm") await Linking.openURL(url);
        }}
      />
      {confirmation && <DialogModal transparent confirmation={confirmation} />}
    </>
  );
}
