import { syncThemeIcon } from "../../yukino/src/remote/browser/src/theme-icon.js";
import { Renderer } from "@yukino.js/backbone";
import { App } from "./app";
import { t } from "./lib/i18n";
import "./index.css";

syncThemeIcon("yukino-theme");

document.title = t("meta.title");
for (const tag of document.querySelectorAll<HTMLMetaElement>(
  'meta[property="og:title"], meta[name="twitter:title"]',
))
  tag.content = document.title;
for (const tag of document.querySelectorAll<HTMLMetaElement>(
  'meta[name="description"], meta[property="og:description"], meta[name="twitter:description"]',
))
  tag.content = t("meta.description");

const root = new Renderer(document.getElementById("root")!);
root.render(<App />);
await root.whenReady();
document
  .getElementById(window.location.hash.slice(1))
  ?.scrollIntoView({ behavior: "instant" });
