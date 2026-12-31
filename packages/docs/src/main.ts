import { syncThemeIcon } from "../../yukino/src/remote/browser/src/theme-icon.js";

const root = document.documentElement;
const theme = document.querySelector<HTMLButtonElement>("[data-theme-toggle]")!;
const storageKey = "yukino-theme";
function themeLabel() {
  theme.ariaLabel = root.classList.contains("dark")
    ? theme.dataset.light!
    : theme.dataset.dark!;
}
themeLabel();
syncThemeIcon(storageKey);
theme.onclick = () => {
  const mode = root.classList.toggle("dark") ? "dark" : "light";
  root.style.colorScheme = mode;
  try {
    localStorage.setItem(storageKey, mode);
  } catch {}
  themeLabel();
};

const menu = document.getElementById("mobile-menu")!;
const toggle = document.querySelector<HTMLButtonElement>("[data-menu-toggle]")!;
function setMenu(open: boolean) {
  menu.hidden = !open;
  toggle.ariaExpanded = String(open);
  document.body.style.overflow = open ? "hidden" : "";
}
toggle.onclick = () => setMenu(Boolean(menu.hidden));
menu.onclick = (event) => {
  if (event.target instanceof Element && event.target.closest("a"))
    setMenu(false);
};
document.addEventListener("keydown", (event) => {
  if (event.key === "Escape" && !menu.hidden) {
    setMenu(false);
    toggle.focus();
  }
});
matchMedia("(min-width:64rem)").onchange = () => setMenu(false);

const header = document.querySelector("[data-navbar]")!;
const bar = document.querySelector<HTMLElement>("[data-progress-bar]")!;
const back = document.querySelector<HTMLButtonElement>("[data-back-top]")!;
back.onclick = () => window.scrollTo({ top: 0, behavior: "smooth" });
function scroll() {
  header.toggleAttribute("data-scrolled", scrollY > 8);
  bar.style.scale =
    String(scrollY / Math.max(1, root.scrollHeight - innerHeight)) + " 1";
  back.hidden = scrollY <= 800;
}
window.addEventListener("scroll", scroll, { passive: true });
window.addEventListener("resize", scroll);
scroll();

for (const button of document.querySelectorAll<HTMLButtonElement>(
  "[data-copy]",
)) {
  const label = button.ariaLabel;
  let timer: number;
  button.onclick = async () => {
    try {
      await navigator.clipboard.writeText(button.dataset.copy!);
    } catch {
      return;
    }
    button.dataset.copied = "";
    button.ariaLabel = button.dataset.copiedLabel!;
    clearTimeout(timer);
    timer = window.setTimeout(() => {
      delete button.dataset.copied;
      button.ariaLabel = label;
    }, 1900);
  };
}
for (const card of document.querySelectorAll<HTMLElement>("[data-spotlight]")) {
  card.onmousemove = (event) => {
    const rect = card.getBoundingClientRect();
    card.style.setProperty("--spot-x", event.clientX - rect.left + "px");
    card.style.setProperty("--spot-y", event.clientY - rect.top + "px");
  };
}
const demo = document.getElementById("terminal-demo")!;
const observer = new IntersectionObserver(([entry]) => {
  if (!entry.isIntersecting) return;
  observer.disconnect();
  void import("./hydrate").then(({ hydrate }) => hydrate(demo));
});
observer.observe(demo);
