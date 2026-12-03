import { View, signal } from "@yukino.js/backbone";
import { cn } from "@/lib/cn";
import { navLinks } from "@/lib/content";
import { icon } from "@/lib/icon";
import { icons } from "@/lib/icons";
import { t } from "@/lib/i18n";
import { animateIn, animateOut, EASE } from "@/lib/motion";
import {
  container,
  focusRing,
  ghostButton,
  glass,
  heading,
  line,
  muted,
  primaryButton,
} from "@/lib/styles";
import { GithubIcon } from "./ui/github-icon";
import { Logo } from "./ui/logo";

type Theme = "light" | "dark";

const STORAGE_KEY = "yukino-theme";

function readInitialTheme(): Theme {
  try {
    const stored = window.localStorage.getItem(STORAGE_KEY);
    if (stored === "light" || stored === "dark") return stored;
  } catch {}
  return window.matchMedia("(prefers-color-scheme: dark)").matches
    ? "dark"
    : "light";
}

function applyTheme(theme: Theme) {
  const root = document.documentElement;
  root.classList.toggle("dark", theme === "dark");
  root.style.colorScheme = theme;
  try {
    window.localStorage.setItem(STORAGE_KEY, theme);
  } catch {}
}

export class Navbar extends View<{ repoUrl: string }> {
  private readonly theme = signal<Theme>(readInitialTheme());
  private readonly scrolled = signal(false);
  private readonly menu = signal<"closed" | "opening" | "open" | "closing">(
    "closed",
  );

  private onScroll = () => {
    this.scrolled.value = window.scrollY > 8;
  };

  protected override init() {
    window.addEventListener("scroll", this.onScroll, { passive: true });
    this.onScroll();
    this.signal.addEventListener(
      "abort",
      () => {
        window.removeEventListener("scroll", this.onScroll);
        document.body.style.overflow = "";
      },
      { once: true },
    );
  }

  private async toggleTheme() {
    const current =
      this.element.querySelector<HTMLElement>("[data-theme-icon]");
    if (current) {
      await animateOut(
        current,
        { opacity: 0, rotate: 90, scale: 0.6 },
        { duration: 0.15 },
      );
    }
    if (this.signal.aborted) return;
    this.theme.value = this.theme.value === "dark" ? "light" : "dark";
    applyTheme(this.theme.value);
    await this.owner.whenReady();
    if (this.signal.aborted) return;
    const next = this.element.querySelector<HTMLElement>("[data-theme-icon]");
    if (next) {
      animateIn(
        next,
        { opacity: [0, 1], rotate: [-90, 0], scale: [0.6, 1] },
        { duration: 0.2 },
      );
    }
  }

  private async toggleMenu() {
    if (this.menu.value !== "closed") return this.closeMenu();

    this.menu.value = "opening";
    document.body.style.overflow = "hidden";
    await this.owner.whenReady();
    if (this.signal.aborted || this.menu.value !== "opening") return;

    const panel = this.element.querySelector<HTMLElement>("[data-mobile-menu]");
    if (panel) {
      await animateIn(
        panel,
        { height: [0, "auto"], opacity: [0, 1] },
        { duration: 0.25, ease: EASE },
      ).finished;
    }
    if (this.menu.value === "opening") this.menu.value = "open";
  }

  private async closeMenu() {
    if (this.menu.value === "closed" || this.menu.value === "closing") return;

    this.menu.value = "closing";
    document.body.style.overflow = "";
    const panel = this.element.querySelector<HTMLElement>("[data-mobile-menu]");
    if (panel) {
      await animateOut(
        panel,
        { height: 0, opacity: 0 },
        { duration: 0.25, ease: EASE },
      );
    }
    this.menu.value = "closed";
  }

  protected override render() {
    return (
      <header
        className={cn(
          "fixed inset-x-0 top-0 z-50 border-b transition-all duration-300",
          this.scrolled.value
            ? cn(
                line,
                glass,
                "shadow-[0_1px_2px_rgb(60_64_67/0.16),0_8px_24px_-14px_rgb(60_64_67/0.3)]",
              )
            : "border-transparent",
        )}
      >
        <nav
          className={cn(
            container,
            "flex h-16 items-center justify-between gap-4",
          )}
        >
          <a
            href="#top"
            className={cn("rounded-xl", focusRing)}
            aria-label={t("nav.ariaHome")}
          >
            <Logo />
          </a>

          <div className="hidden items-center gap-0.5 lg:flex">
            {navLinks.map((link) => (
              <a
                href={link.href}
                className={cn(
                  "rounded-full px-3 py-2 text-sm font-medium transition-colors",
                  muted,
                  "hover:bg-brand-500/8 hover:text-[#202124] dark:hover:bg-white/8 dark:hover:text-[#e8eaed]",
                  focusRing,
                )}
              >
                {t(`nav.${link.id}`)}
              </a>
            ))}
          </div>

          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => void this.toggleTheme()}
              aria-label={
                this.theme.value === "dark"
                  ? t("nav.ariaThemeToLight")
                  : t("nav.ariaThemeToDark")
              }
              className={cn(ghostButton, "h-9 w-9 px-0", focusRing)}
            >
              <span data-theme-icon className="grid place-items-center">
                {this.theme.value === "dark"
                  ? icon(icons.sun, "h-4 w-4")
                  : icon(icons.moon, "h-4 w-4")}
              </span>
            </button>

            <a
              href={this.props.repoUrl}
              target="_blank"
              rel="noreferrer"
              aria-label={t("nav.ariaGithub")}
              className={cn(ghostButton, "h-9 w-9 px-0", focusRing)}
            >
              <GithubIcon className="h-4.5 w-4.5" />
            </a>

            <a
              href="#install"
              className={cn(
                primaryButton,
                "hidden h-9 px-4 sm:inline-flex",
                focusRing,
              )}
            >
              {t("common.getStarted")}
              {icon(icons.arrowRight, "h-4 w-4")}
            </a>

            <button
              type="button"
              onClick={() => void this.toggleMenu()}
              aria-label={t("nav.ariaMenu")}
              aria-expanded={this.menu.value !== "closed"}
              className={cn(ghostButton, "h-9 w-9 px-0 lg:hidden", focusRing)}
            >
              {this.menu.value !== "closed"
                ? icon(icons.x, "h-5 w-5")
                : icon(icons.menu, "h-5 w-5")}
            </button>
          </div>
        </nav>

        {this.menu.value !== "closed" ? (
          <div
            data-mobile-menu
            className={cn(
              "max-h-[calc(100dvh-4rem)] border-t lg:hidden",
              this.menu.value === "open"
                ? "overflow-y-auto"
                : "overflow-hidden",
              line,
              glass,
              this.menu.value === "opening" ? "opacity-0" : undefined,
            )}
          >
            <div className={cn(container, "flex flex-col gap-1 py-4")}>
              {navLinks.map((link) => (
                <a
                  href={link.href}
                  onClick={() => void this.closeMenu()}
                  className={cn(
                    "rounded-xl px-3 py-2.5 text-base font-medium transition-colors",
                    heading,
                    "hover:bg-brand-50/80 dark:hover:bg-white/8",
                  )}
                >
                  {t(`nav.${link.id}`)}
                </a>
              ))}
              <a
                href="#install"
                onClick={() => void this.closeMenu()}
                className={cn(primaryButton, "mt-2 w-full")}
              >
                {t("common.getStarted")}
                {icon(icons.arrowRight, "h-4 w-4")}
              </a>
            </div>
          </div>
        ) : null}
      </header>
    );
  }
}
