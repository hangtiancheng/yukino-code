import "../global.css";

import "~/lib/i18n";
import { useTranslation } from "react-i18next";
import { DarkTheme, DefaultTheme, Stack, ThemeProvider } from "expo-router";
import { StatusBar } from "expo-status-bar";
import { MonoFont, useMonoFamily, usePalette } from "~/components/theme";
import { KeyboardProvider } from "react-native-keyboard-controller";

export default function Layout() {
  const { t } = useTranslation();
  const { dark, paper, tint } = usePalette();
  const mono = useMonoFamily();
  return (
    <MonoFont value={mono}>
      <KeyboardProvider>
        <ThemeProvider value={dark ? DarkTheme : DefaultTheme}>
          <StatusBar style={dark ? "light" : "dark"} />
          <Stack
            screenOptions={{
              headerShadowVisible: false,
              headerStyle: { backgroundColor: paper },
              headerTintColor: tint,
              contentStyle: { backgroundColor: paper },
            }}
          >
            <Stack.Screen
              name="index"
              options={{ headerShown: false, title: t("connect.title") }}
            />
            <Stack.Screen name="chat" options={{ title: "Yukino" }} />
          </Stack>
        </ThemeProvider>
      </KeyboardProvider>
    </MonoFont>
  );
}
