import { I18nextProvider } from "react-i18next";
import { i18n } from "./lib/i18n";
import { hydrateRoot } from "react-dom/client";
import { TerminalTabs } from "./components/terminal-showcase";

export function hydrate(element: HTMLElement) {
  hydrateRoot(
    element,
    <I18nextProvider i18n={i18n}>
      <TerminalTabs />
    </I18nextProvider>,
    { identifierPrefix: "demo-" },
  );
}
