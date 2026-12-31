import "./assets/main.css";

import { MiniMonitor } from "@renderer/components/mini-monitor";
import { WindowFrame } from "@renderer/components/window-frame";
import { applyTheme } from "@renderer/lib/theme";
import { i18n } from "@shared/i18n";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createRoot } from "react-dom/client";
import { I18nextProvider } from "react-i18next";

import { syncThemeIcon } from "../../../../yukino/src/remote/browser/src/theme-icon.js";

syncThemeIcon();

applyTheme(window.matchMedia("(prefers-color-scheme: dark)").matches);
const root = createRoot(document.getElementById("root")!);
if (window.monitorApi) {
  root.render(
    <I18nextProvider i18n={i18n}>
      <MiniMonitor api={window.monitorApi} />
    </I18nextProvider>,
  );
} else {
  const { default: App } = await import("@renderer/app");
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, networkMode: "always", staleTime: 1000 },
      mutations: { networkMode: "always" },
    },
  });

  root.render(
    <I18nextProvider i18n={i18n}>
      <QueryClientProvider client={queryClient}>
        <WindowFrame>
          <App />
        </WindowFrame>
      </QueryClientProvider>
    </I18nextProvider>,
  );
}
