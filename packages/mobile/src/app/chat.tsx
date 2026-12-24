import { useTranslation } from "react-i18next";
import {
  GlassView,
  isGlassEffectAPIAvailable,
  isLiquidGlassAvailable,
} from "expo-glass-effect";
import { Redirect, Stack, router } from "expo-router";
import {
  ArrowDown,
  ArrowLeft,
  ChevronLeft,
  History,
  Settings2,
  Terminal,
} from "lucide-react-native";
import { useLayoutEffect, useState } from "react";
import { ActivityIndicator, FlatList, Text, View } from "react-native";
import { KeyboardAvoidingView } from "react-native-keyboard-controller";
import { SafeAreaView } from "react-native-safe-area-context";
import { Composer } from "~/components/composer";
import { levelLabel, modeLabel } from "~/lib/i18n";
import { Dialogs } from "~/components/dialogs";
import { Message } from "~/components/transcript";
import { body, hint, usePalette } from "~/components/theme";
import { Action, Button, Row } from "~/components/ui";
import { useConnection } from "~/lib/connection";
import { transcriptScroll } from "~/lib/transcript-scroll";
import { useTarget, type Target } from "~/lib/target";

const glass =
  process.env.EXPO_OS === "ios" &&
  isGlassEffectAPIAvailable() &&
  isLiquidGlassAvailable();

export default function Chat() {
  const target = useTarget((s) => s.target);
  const [generation, restart] = useState(0);
  return target ? (
    <Workspace
      key={generation}
      target={target}
      restart={() => {
        restart((n) => n + 1);
      }}
    />
  ) : (
    <Redirect href="/" />
  );
}
function Workspace({
  target,
  restart,
}: {
  target: Target;
  restart: () => void;
}) {
  const { t } = useTranslation();
  const { chat, send, requestApp, requestFile, error, reconnect } =
    useConnection(target);
  const { state: s } = chat;
  const [menu, setMenu] = useState(false);
  const { tint } = usePalette();
  const [showJump, setShowJump] = useState(false);
  const [{ ref, jump, cancel, handlers }] = useState(() =>
    transcriptScroll(setShowJump),
  );
  useLayoutEffect(() => {
    jump();
    return cancel;
  }, [jump, cancel, s.session, s.transcriptRevision]);
  const online = s.connection === "connected";
  const host =
    target.kind === "local" ? t("workspace.device") : target.endpoint.host;
  const title = s.cwd.split(/[\\/]/).filter(Boolean).at(-1) ?? host;
  const status = [
    title === host ? "" : host,
    s.model,
    levelLabel(t, s.thinkingLevel),
  ]
    .filter(Boolean)
    .join(" · ");
  const resume = () =>
    send({ type: "user_message", data: { content: "/resume" } });

  const jumpButton = (
    <Action
      testID="chat-jump"
      label={t("chat.jump")}
      icon={ArrowDown}
      onPress={jump}
    />
  );
  return (
    <SafeAreaView
      edges={["left", "right", "bottom"]}
      className="flex-1 bg-paper dark:bg-night"
    >
      <Stack.Screen
        options={{
          title,
          headerLeft: () => (
            <Action
              testID="chat-back"
              icon={process.env.EXPO_OS === "ios" ? ChevronLeft : ArrowLeft}
              label={t("common.back")}
              onPress={() => {
                router.back();
              }}
            />
          ),
          headerRight: () => (
            <View className="flex-row">
              <Action
                testID="chat-sessions"
                icon={History}
                label={t("sessions.resume")}
                disabled={!online}
                onPress={resume}
              />
              <Action
                testID="chat-settings"
                icon={Settings2}
                label={t("workspace.settings")}
                disabled={!online}
                onPress={() => {
                  setMenu(true);
                }}
              />
            </View>
          ),
        }}
      />
      <KeyboardAvoidingView
        automaticOffset
        behavior="padding"
        style={{ flex: 1 }}
      >
        <View className="flex-row flex-wrap items-center gap-2 px-5 pb-2">
          <View
            className={`h-2 w-2 rounded-full ${online ? "bg-emerald-500" : "bg-amber-500"}`}
          />
          <Text
            className={`${hint} min-w-24 flex-1`}
            numberOfLines={2}
            ellipsizeMode="middle"
          >
            {online
              ? status || t("workspace.connected")
              : error
                ? t("workspace.offline")
                : s.connection === "connecting"
                  ? t("workspace.connecting")
                  : t("workspace.reconnecting")}
          </Text>
          {!!s.permissionMode && (
            <Text
              className={`max-w-full rounded-lg px-2 py-1 text-xs font-semibold ${s.permissionMode === "bypassPermissions" ? "bg-rose-100 text-rose-800 dark:bg-rose-950 dark:text-rose-200" : "bg-sky-100 text-sky-900 dark:bg-sky-950 dark:text-sky-200"}`}
            >
              {modeLabel(t, s.permissionMode)}
            </Text>
          )}
        </View>
        {!online && (
          <View className="gap-3 px-5 py-3">
            {!error && <ActivityIndicator />}
            {!!error && (
              <Text selectable className={body}>
                {error}
              </Text>
            )}
            {s.connection === "unauthorized" ? (
              <Button
                testID="chat-change-link"
                label={t("workspace.changeLink")}
                onPress={() => {
                  router.back();
                }}
              />
            ) : (
              (error || s.connection === "reconnecting") && (
                <Button
                  testID="chat-retry"
                  label={
                    target.kind === "local"
                      ? t("workspace.restart")
                      : t("workspace.retry")
                  }
                  onPress={target.kind === "local" ? restart : reconnect}
                />
              )
            )}
          </View>
        )}
        <View className="flex-1">
          <FlatList
            ref={ref}
            data={s.items}
            keyExtractor={(item) => item.id}
            extraData={online}
            contentContainerStyle={{ padding: 16, gap: 14, flexGrow: 1 }}
            keyboardShouldPersistTaps="handled"
            keyboardDismissMode="on-drag"
            contentInsetAdjustmentBehavior="never"
            scrollEventThrottle={16}
            {...handlers}
            renderItem={({ item }) => (
              <Message
                requestApp={requestApp}
                item={item}
                send={send}
                online={online}
              />
            )}
            ListEmptyComponent={
              online ? (
                <View className="flex-1 justify-center gap-3 px-2">
                  <View className="self-start rounded-2xl bg-sky-100 p-3 dark:bg-sky-950">
                    <Terminal size={28} color={tint} />
                  </View>
                  <Text className="text-2xl font-semibold text-ink dark:text-white">
                    {s.model ? t("chat.new") : t("chat.setup")}
                  </Text>
                  <Text selectable className={hint}>
                    {target.kind === "local"
                      ? t("chat.localNotice")
                      : s.cwd || host}
                  </Text>
                  {s.model ? (
                    <>
                      <Row
                        testID="chat-resume"
                        label={t("chat.resume")}
                        onPress={resume}
                      />
                      <Row
                        testID="chat-commands"
                        label={t("chat.browse")}
                        onPress={() =>
                          send({
                            type: "user_message",
                            data: { content: "/help" },
                          })
                        }
                      />
                    </>
                  ) : (
                    <Button
                      testID="chat-provider"
                      primary
                      label={t("chat.provider")}
                      onPress={() =>
                        send({ type: "provider_list_request", data: {} })
                      }
                    />
                  )}
                </View>
              ) : undefined
            }
          />
          {showJump && s.items.length > 0 && (
            <View className="absolute bottom-3 self-center">
              {glass ? (
                <GlassView isInteractive style={{ borderRadius: 24 }}>
                  {jumpButton}
                </GlassView>
              ) : (
                <View className="rounded-full border border-sky-200 bg-white dark:border-sky-800 dark:bg-slab">
                  {jumpButton}
                </View>
              )}
            </View>
          )}
        </View>
        <Composer
          requestFile={requestFile}
          chat={chat}
          send={send}
          onSent={jump}
        />
      </KeyboardAvoidingView>
      <Dialogs
        chat={chat}
        send={send}
        menu={menu}
        host={host}
        unencrypted={target.kind === "cloud" && !target.endpoint.secure}
        close={() => {
          setMenu(false);
        }}
      />
    </SafeAreaView>
  );
}
