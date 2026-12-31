import { useTranslation } from "react-i18next";
import { setStringAsync } from "expo-clipboard";
import { Check, Copy } from "lucide-react-native";
import { memo, use, useEffect, useMemo, useState } from "react";
import { ScrollView, Text, View } from "react-native";
import { highlight, languageFor } from "~/lib/syntax";
import { hint, panel, MonoFont, usePalette } from "./theme";
import { Action } from "./ui";

export function CodeTokens({ text, path }: { text: string; path: string }) {
  const { dark } = usePalette();
  const spans = useMemo(() => highlight(text, path, dark), [text, path, dark]);
  return (
    <>
      {spans.map(({ text, color }, index) =>
        color ? (
          <Text key={index} style={{ color }}>
            {text}
          </Text>
        ) : (
          text
        ),
      )}
    </>
  );
}

export const Code = memo(function Code({
  text,
  path,
}: {
  text: string;
  path: string;
}) {
  const { t } = useTranslation();
  const fontFamily = use(MonoFont);
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const timer = setTimeout(() => {
      setCopied(false);
    }, 1800);
    return () => {
      clearTimeout(timer);
    };
  }, [copied]);
  const language = languageFor(path);
  const lines = useMemo(() => text.split("\n").length, [text]);
  return (
    <View className={`${panel} my-1 overflow-hidden`}>
      <View className="flex-row items-center justify-between border-b border-slate-200 bg-slate-50 pl-4 dark:border-slate-700 dark:bg-slate-800">
        <Text style={{ fontFamily }} className={`${hint} flex-1`}>
          {language === "text" ? t("code.text") : language} ·{" "}
          {t("code.lines", { count: lines })}
        </Text>
        <Action
          testID="code-copy"
          icon={copied ? Check : Copy}
          label={copied ? t("code.copied") : t("code.copy")}
          onPress={() =>
            void setStringAsync(text)
              .then(setCopied)
              .catch(() => {
                setCopied(false);
              })
          }
        />
      </View>
      <ScrollView horizontal contentContainerStyle={{ padding: 16 }}>
        <View>
          <Text
            selectable
            style={{ fontFamily }}
            className="text-sm leading-5 text-ink dark:text-slate-100"
          >
            <CodeTokens text={text} path={path} />
          </Text>
        </View>
      </ScrollView>
    </View>
  );
});
