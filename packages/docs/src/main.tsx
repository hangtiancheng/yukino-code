import { syncThemeIcon } from "../../yukino/src/remote/browser/src/theme-icon.js";
import { ViewFrame } from "@yukino.js/backbone";
import { App } from "./app";
import "./index.css";

syncThemeIcon("yukino-theme");

const root = new ViewFrame(document.getElementById("root")!);
await root.mountView(App, {});
await root.whenReady();
document
  .getElementById(window.location.hash.slice(1))
  ?.scrollIntoView({ behavior: "instant" });

if (import.meta.hot) import.meta.hot.dispose(() => root.destroy());
