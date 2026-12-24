import { createRoot } from "react-dom/client";

import { syncThemeIcon } from "./theme-icon.js";

import { App } from "#/app.js";
import { TooltipProvider } from "#/components/ui/tooltip.js";
import "./main.css";

syncThemeIcon();

const rootEl = document.getElementById("root");
if (!rootEl) {
  throw new Error("Root element #root not found");
}

createRoot(rootEl).render(
  <TooltipProvider>
    <App />
  </TooltipProvider>,
);
