import "./assets/main.css";

import { MiniMonitor } from "@renderer/components/mini-monitor";
import { WindowFrame } from "@renderer/components/window-frame";
import { applyTheme } from "@renderer/lib/theme";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { createRoot } from "react-dom/client";

import { syncThemeIcon } from "../../../../yukino/src/remote/browser/src/theme-icon.js";

syncThemeIcon();

applyTheme(window.matchMedia("(prefers-color-scheme: dark)").matches);
const root = createRoot(document.getElementById("root")!);
if (window.monitorApi) {
  root.render(<MiniMonitor api={window.monitorApi} />);
} else {
  const { default: App } = await import("@renderer/app");
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false, networkMode: "always", staleTime: 1000 },
      mutations: { networkMode: "always" },
    },
  });

  root.render(
    <QueryClientProvider client={queryClient}>
      <WindowFrame>
        <App />
      </WindowFrame>
    </QueryClientProvider>,
  );
}
