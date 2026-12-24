import { useTranslation } from "react-i18next";
import { Host, Switch } from "@expo/ui";
import { getStringAsync } from "expo-clipboard";
import { Image } from "expo-image";
import { router, useFocusEffect } from "expo-router";
import * as SecureStore from "expo-secure-store";
import {
  ArrowRight,
  ClipboardPaste,
  Cloud,
  Eye,
  EyeOff,
  Smartphone,
} from "lucide-react-native";
import { useCallback, useEffect, useState } from "react";
import { ActivityIndicator, Text, View } from "react-native";
import { KeyboardAwareScrollView } from "react-native-keyboard-controller";
import { SafeAreaView } from "react-native-safe-area-context";
import { body, hint, panel, errorText, usePalette } from "~/components/theme";
import { Action, Button, Field } from "~/components/ui";
import darkIcon from "../../assets/h-icon.png";
import lightMark from "../../assets/h-mark.png";
import { InviteError, parseInvite } from "~/lib/endpoint";
import { checkNetwork, harness, useTarget, type Target } from "~/lib/target";

const key = "yukino.invite";

// Expose the native toggle as an onPress target for agent-cli.
function RememberLink({
  onPress,
  ...props
}: {
  testID: string;
  value: boolean;
  disabled: boolean;
  onPress: () => void;
}) {
  const { t } = useTranslation();
  return (
    <Host matchContents>
      <Switch
        {...props}
        label={t("connect.remember")}
        onValueChange={onPress}
      />
    </Host>
  );
}

export default function Connect() {
  const { t } = useTranslation();
  const { dark, tint } = usePalette();
  const [invite, setInvite] = useState("");
  const [busy, setBusy] = useState(true);
  const [error, setError] = useState<InviteError["key"]>();
  const [remember, setRemember] = useState(false);
  const [visible, setVisible] = useState(false);
  useFocusEffect(
    useCallback(() => {
      useTarget.setState({ target: null });
    }, []),
  );
  useEffect(() => {
    void SecureStore.getItemAsync(key)
      .then((value) => {
        if (value) {
          setInvite(value);
          setRemember(true);
        }
      })
      .catch(() => {
        setError("loadFailed");
      })
      .finally(() => {
        setBusy(false);
      });
  }, []);
  function open(target: Target) {
    useTarget.setState({ target });
    setVisible(false);
    router.push("/chat");
  }
  async function connect() {
    if (busy || !invite.trim()) return;
    setBusy(true);
    setError(undefined);
    try {
      const endpoint = parseInvite(invite);
      await checkNetwork(endpoint);
      try {
        if (remember) await SecureStore.setItemAsync(key, invite.trim());
        else await SecureStore.deleteItemAsync(key);
      } catch {
        setError(remember ? "saveFailed" : "removeFailed");
        return;
      }
      open({ kind: "cloud", endpoint });
    } catch (e) {
      setError(e instanceof InviteError ? e.key : "failed");
    } finally {
      setBusy(false);
    }
  }
  async function paste() {
    try {
      const text = (await getStringAsync()).trim();
      if (!text) {
        setError("clipboardEmpty");
        return;
      }
      setInvite(text);
      setError(undefined);
    } catch {
      setError("clipboardFailed");
    }
  }
  return (
    <SafeAreaView className="flex-1 bg-paper dark:bg-night">
      <KeyboardAwareScrollView
        bottomOffset={30}
        keyboardShouldPersistTaps="handled"
        contentContainerStyle={{
          flexGrow: 1,
          justifyContent: "center",
          padding: 20,
        }}
      >
        <View className="w-full max-w-xl self-center gap-5 py-6">
          <View className="flex-row items-center justify-center gap-3">
            <Image
              source={dark ? darkIcon : lightMark}
              tintColor={dark ? undefined : tint}
              style={{
                width: 54,
                height: 54,
                borderRadius: 14,
                backgroundColor: dark ? undefined : "#e0f2fe",
              }}
            />
            <Text className="text-3xl font-bold tracking-tight text-ink dark:text-white">
              Yukino
            </Text>
          </View>
          <View className={`${panel} gap-4 p-5`}>
            <View className="flex-row items-center gap-3">
              <Cloud color={tint} size={24} />
              <Text className={`${body} flex-1 font-bold`}>
                {t("connect.remote")}
              </Text>
            </View>
            <Text className={hint}>{t("connect.instructions")}</Text>
            <View className="gap-1">
              <Field
                testID="connect-invite"
                label={t("connect.invite")}
                value={invite}
                editable={!busy}
                placeholder={t("connect.placeholder")}
                secureTextEntry={!visible}
                autoComplete="off"
                spellCheck={false}
                onChangeText={(v) => {
                  setInvite(v);
                  setError(undefined);
                }}
                onSubmitEditing={() => void connect()}
                returnKeyType="go"
              />
              <View className="flex-row flex-wrap items-center justify-end py-1">
                <View className="mr-auto max-w-full">
                  <RememberLink
                    testID="connect-remember"
                    value={remember}
                    disabled={busy}
                    onPress={() => {
                      setRemember(!remember);
                      if (remember)
                        void SecureStore.deleteItemAsync(key).catch(() => {
                          setError("removeFailed");
                        });
                    }}
                  />
                </View>
                <View className="flex-row">
                  <Action
                    testID="connect-visibility"
                    icon={visible ? EyeOff : Eye}
                    label={visible ? t("connect.hide") : t("connect.show")}
                    onPress={() => {
                      setVisible(!visible);
                    }}
                  />
                  <Action
                    testID="connect-paste"
                    icon={ClipboardPaste}
                    label={t("connect.paste")}
                    onPress={() => void paste()}
                    disabled={busy}
                  />
                </View>
              </View>
              {!!error && (
                <Text selectable className={`${errorText} mb-2`}>
                  {t(`connect.${error}`)}
                </Text>
              )}
              {busy ? (
                <ActivityIndicator />
              ) : (
                <Button
                  testID="connect-submit"
                  primary
                  icon={ArrowRight}
                  label={t("connect.title")}
                  onPress={() => void connect()}
                  disabled={!invite.trim()}
                />
              )}
            </View>
          </View>
          {process.env.EXPO_OS === "android" && (
            <View className={`${panel} gap-3 p-5`}>
              <View className="flex-row items-center gap-3">
                <Smartphone size={22} color={tint} />
                <Text className={`${body} flex-1 font-bold`}>
                  {t("connect.local")}
                </Text>
              </View>
              <Text className={hint}>
                {harness?.available
                  ? t("connect.localDescription")
                  : t("connect.localRequires")}
              </Text>
              {harness?.available && (
                <Button
                  testID="connect-local"
                  label={t("connect.start")}
                  disabled={busy}
                  onPress={() => {
                    open({ kind: "local" });
                  }}
                />
              )}
            </View>
          )}
        </View>
      </KeyboardAwareScrollView>
    </SafeAreaView>
  );
}
