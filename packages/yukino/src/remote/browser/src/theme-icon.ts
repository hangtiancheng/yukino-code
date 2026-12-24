export function syncThemeIcon(storageKey?: string) {
  const root = document.documentElement;
  const lightLinks = document.querySelectorAll<HTMLLinkElement>(
    'link[rel~="icon"][href*="h-mark"]',
  );
  const darkLinks = document.querySelectorAll<HTMLLinkElement>(
    'link[rel~="icon"][href*="h-icon"]',
  );
  if (!lightLinks.length && !darkLinks.length) {
    return;
  }

  const media = window.matchMedia("(prefers-color-scheme: dark)");

  function storedTheme() {
    if (!storageKey) {
      return null;
    }
    let raw;
    try {
      raw = window.localStorage.getItem(storageKey);
    } catch {
      return null;
    }
    return raw === "dark" || raw === "light" ? raw : null;
  }

  function resolve() {
    const dataTheme = root.dataset.theme;
    if (dataTheme === "dark" || dataTheme === "light") {
      return dataTheme;
    }
    const colorMode = root.dataset.colorMode;
    if (colorMode === "dark" || colorMode === "light") {
      return colorMode;
    }
    if (root.classList.contains("dark") || root.classList.contains("mocha")) {
      return "dark";
    }
    if (root.classList.contains("light") || root.classList.contains("latte")) {
      return "light";
    }
    return storedTheme() ?? (media.matches ? "dark" : "light");
  }

  function apply() {
    const dark = resolve() === "dark";
    for (const link of lightLinks) {
      link.media = dark ? "not all" : "all";
    }
    for (const link of darkLinks) {
      link.media = dark ? "all" : "not all";
    }
  }

  apply();
  new MutationObserver(apply).observe(root, {
    attributes: true,
    attributeFilter: ["class", "data-theme", "data-color-mode"],
  });
  media.addEventListener("change", apply);
  window.addEventListener("storage", apply);
}
