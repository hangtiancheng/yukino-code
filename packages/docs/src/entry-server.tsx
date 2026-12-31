import { renderToString } from "react-dom/server";
import { App } from "./app";
import { I18nextProvider } from "react-i18next";
import { i18n } from "./lib/i18n";
import { TerminalTabs } from "./components/terminal-showcase";

export const base = import.meta.env.BASE_URL;
export function render(template: string) {
  const tabsHtml = renderToString(
    <I18nextProvider i18n={i18n}>
      <TerminalTabs />
    </I18nextProvider>,
    { identifierPrefix: "demo-" },
  );
  const html = renderToString(
    <I18nextProvider i18n={i18n}>
      <App tabsHtml={tabsHtml} />
    </I18nextProvider>,
  );
  const escape = (text: string) =>
    text
      .replaceAll("&", "&amp;")
      .replaceAll('"', "&quot;")
      .replaceAll("<", "&lt;");
  return template
    .replaceAll("__DOCS_TITLE__", () => escape(i18n.t("meta.title")))
    .replaceAll("__DOCS_DESCRIPTION__", () =>
      escape(i18n.t("meta.description")),
    )
    .replace("<!--app-->", () => html);
}
