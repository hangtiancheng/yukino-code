import { useTranslation } from "react-i18next";
import { CircleHelp, TriangleAlert, X } from "lucide-react-native";
import { useEffect, type ReactNode } from "react";
import {
  Keyboard,
  Modal,
  Pressable,
  ScrollView,
  Text,
  View,
} from "react-native";
import { KeyboardAvoidingView } from "react-native-keyboard-controller";
import { SafeAreaView } from "react-native-safe-area-context";
import type { Confirmation } from "~/lib/confirmation";
import { body, panel, usePalette } from "./theme";
import { Action, Button } from "./ui";

function ConfirmationCard({ prompt }: { prompt: Confirmation }) {
  const { t } = useTranslation();
  const { tint, danger } = usePalette();
  const { testID, title, message, action, alternative, destructive, choose } =
    prompt;
  const Icon = destructive ? TriangleAlert : CircleHelp;
  useEffect(() => {
    Keyboard.dismiss();
  }, []);
  const cancel = () => {
    choose("cancel");
  };
  return (
    <View
      className="absolute inset-0 bg-slate-950/50 dark:bg-black/70"
      accessibilityViewIsModal
      onAccessibilityEscape={cancel}
    >
      <Pressable
        testID={`${testID}-backdrop`}
        accessible={false}
        className="absolute inset-0"
        onPress={cancel}
      />
      <SafeAreaView
        pointerEvents="box-none"
        className="m-5 flex-1 items-center justify-center"
      >
        <View
          testID={testID}
          className={`${panel} w-full max-w-sm shrink overflow-hidden`}
        >
          <ScrollView
            style={{ flexGrow: 0 }}
            contentContainerStyle={{ gap: 16, padding: 20 }}
            keyboardShouldPersistTaps="handled"
          >
            <View className="flex-row items-center gap-3">
              <View
                className={`rounded-2xl p-3 ${destructive ? "bg-rose-50 dark:bg-rose-950" : "bg-sky-50 dark:bg-sky-950"}`}
              >
                <Icon size={22} color={destructive ? danger : tint} />
              </View>
              <Text
                testID={`${testID}-title`}
                accessibilityRole="header"
                className="flex-1 text-xl font-bold text-ink dark:text-white"
              >
                {title}
              </Text>
            </View>
            <Text testID={`${testID}-message`} selectable className={body}>
              {message}
            </Text>
            <View className="gap-2">
              {alternative && (
                <Button
                  testID={alternative.testID}
                  primary
                  label={alternative.label}
                  onPress={() => {
                    choose("alternative");
                  }}
                />
              )}
              <Button
                testID={`${testID}-confirm`}
                primary
                destructive={destructive}
                label={action}
                onPress={() => {
                  choose("confirm");
                }}
              />
              <Button
                testID={`${testID}-cancel`}
                label={t("common.cancel")}
                onPress={cancel}
              />
            </View>
          </ScrollView>
        </View>
      </SafeAreaView>
    </View>
  );
}

export function DialogModal({
  children,
  confirmation,
  close,
  transparent = false,
}: {
  children?: ReactNode;
  confirmation?: Confirmation;
  close?: () => void;
  transparent?: boolean;
}) {
  return (
    <Modal
      visible
      transparent={transparent}
      animationType={children ? "slide" : "fade"}
      onRequestClose={
        confirmation
          ? () => {
              confirmation.choose("cancel");
            }
          : close
      }
    >
      {children && (
        <View
          style={{ flex: 1 }}
          pointerEvents={confirmation ? "none" : "auto"}
          accessibilityElementsHidden={!!confirmation}
          importantForAccessibility={
            confirmation ? "no-hide-descendants" : "auto"
          }
        >
          {children}
        </View>
      )}
      {confirmation && <ConfirmationCard prompt={confirmation} />}
    </Modal>
  );
}
export function Sheet({
  testID,
  confirmation,
  title,
  children,
  close,
}: {
  testID: string;
  confirmation?: Confirmation;
  title: string;
  children: ReactNode;
  close?: () => void;
}) {
  const { t } = useTranslation();
  return (
    <DialogModal transparent close={close} confirmation={confirmation}>
      <KeyboardAvoidingView style={{ flex: 1 }} behavior="padding">
        <View className="flex-1 justify-end bg-slate-900/30 dark:bg-black/50">
          {close && (
            <Pressable
              testID={`${testID}-backdrop`}
              accessible={false}
              onPress={close}
              className="absolute inset-0"
            />
          )}
          <SafeAreaView
            testID={testID}
            edges={["bottom", "left", "right"]}
            className="overflow-hidden rounded-t-3xl bg-white dark:bg-slab"
            style={{ maxHeight: "90%" }}
          >
            <View className="shrink px-5 pt-2">
              <View className="mb-2 flex-row items-center justify-between">
                <Text
                  accessibilityRole="header"
                  className="flex-1 text-xl font-bold text-ink dark:text-white"
                >
                  {title}
                </Text>
                {close && (
                  <Action
                    testID={`${testID}-close`}
                    label={t("common.close")}
                    icon={X}
                    onPress={close}
                  />
                )}
              </View>
              <ScrollView
                keyboardShouldPersistTaps="handled"
                contentContainerStyle={{ gap: 12, paddingBottom: 20 }}
              >
                {children}
              </ScrollView>
            </View>
          </SafeAreaView>
        </View>
      </KeyboardAvoidingView>
    </DialogModal>
  );
}
