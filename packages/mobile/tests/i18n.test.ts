import { expect, it } from "vitest";
import { i18n, levelLabel, modeLabel, statusLabel } from "~/lib/i18n";
import { InviteError, parseInvite } from "~/lib/endpoint";
import { workspaceRequests } from "~/lib/workspace";
import en from "~/locales/en.json";
import nativeEn from "~/locales/native-en.json";
import config from "../app.json";

it("offers English only in the app and native settings", () => {
  expect(Object.keys(i18n.store.data)).toEqual(["en"]);
  expect(i18n.resolvedLanguage).toBe("en");
  expect(i18n.getFixedT("fr")("sessions.messages", { count: 2 })).toBe(
    "2 messages",
  );
  expect(config.expo.locales).toEqual({ en: "./src/locales/native-en.json" });
  expect(config.expo.plugins).toContainEqual([
    "expo-localization",
    { supportedLocales: ["en"] },
  ]);
  const catalogs: Record<string, Record<string, string>>[] = [en, nativeEn];
  for (const catalog of catalogs) {
    for (const messages of Object.values(catalog)) {
      for (const message of Object.values(messages)) {
        expect(message.trim()).not.toBe("");
      }
    }
  }
  expect(en.composer.hint).toContain("/");
  expect(en.composer.hint).toContain("@");
});

it("localizes counts and keeps interpolated user content intact", () => {
  expect(i18n.t("sessions.messages", { count: 1 })).toBe("1 message");
  expect(i18n.t("sessions.messages", { count: 2 })).toBe("2 messages");
  expect(i18n.t("images.remove", { name: "A&B.png" })).toBe("Remove A&B.png");
  expect(i18n.t("permissions.request", { tool: "Edit" })).toBe("Allow Edit?");
});

it("translates known labels without rewriting unknown server values", () => {
  const t = i18n.getFixedT("en");
  expect(levelLabel(t, "xhigh")).toBe(en.levels.xhigh);
  expect(modeLabel(t, "bypassPermissions")).toBe(en.modes.bypassPermissions);
  expect(statusLabel(t, "in_progress")).toBe(en.status.in_progress);
  expect(statusLabel(t, "custom")).toBe("custom");
});

it("keeps invite errors translatable and localizes disconnected file requests", async () => {
  expect(() => parseInvite("https://example.org/")).toThrow(
    new InviteError("invalidToken"),
  );
  const files = workspaceRequests(() => false);
  await expect(files.request({ op: "list", path: "" })).rejects.toThrow(
    en.workspace.disconnected,
  );
});
