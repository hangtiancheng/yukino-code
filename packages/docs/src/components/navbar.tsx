import {
  useComputed,
  useEffect,
  useRef,
  useSignal,
  useMemo,
} from "@yukino.js/backbone";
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

export function Navbar({ repoUrl }: { repoUrl: string }) {
  const theme = useSignal(useMemo(readInitialTheme, []));
  const themeIcon = useRef<HTMLSpanElement>(null);
  const scrolled = useSignal(window.scrollY > 8);
  const menu = useSignal(false);
  const panel = useRef<HTMLDivElement>(null);
  const expanded = menu.value;

  useEffect(() => {
    const onScroll = () => {
      scrolled.value = window.scrollY > 8;
    };
    window.addEventListener("scroll", onScroll, { passive: true });
    return () => window.removeEventListener("scroll", onScroll);
  }, []);

  const headerClass = useComputed(
    () =>
      cn(
        "fixed inset-x-0 top-0 z-50 border-b transition-all duration-300",
        scrolled.value
          ? cn(
              line,
              glass,
              "shadow-[0_1px_2px_rgb(60_64_67/0.16),0_8px_24px_-14px_rgb(60_64_67/0.3)]",
            )
          : "border-transparent",
      ),
    [],
  );
  const themeLabel = useComputed(
    () =>
      theme.value === "dark"
        ? t("nav.ariaThemeToLight")
        : t("nav.ariaThemeToDark"),
    [],
  );
  const symbol = useComputed(
    () => icon(theme.value === "dark" ? icons.sun : icons.moon, "h-4 w-4"),
    [],
  );
  async function toggleTheme() {
    const el = themeIcon.current;
    if (!el) return;
    await animateOut(
      el,
      { opacity: 0, rotate: 90, scale: 0.6 },
      { duration: 0.15 },
    );
    if (themeIcon.current !== el) return;
    theme.value = theme.value === "dark" ? "light" : "dark";
    applyTheme(theme.value);
    animateIn(
      el,
      { opacity: [0, 1], rotate: [-90, 0], scale: [0.6, 1] },
      { duration: 0.2 },
    );
  }

  useEffect(() => {
    const el = panel.current;
    if (!expanded || !el) return;
    const { overflow } = document.body.style;
    document.body.style.overflow = "hidden";
    const animation = animateIn(
      el,
      { height: [0, "auto"], opacity: [0, 1] },
      { duration: 0.25, ease: EASE },
    );
    return () => {
      animation.stop();
      document.body.style.overflow = overflow;
    };
  }, [expanded]);

  async function closeMenu() {
    const el = panel.current;
    if (!el) return;
    await animateOut(
      el,
      { height: 0, opacity: 0 },
      { duration: 0.25, ease: EASE },
    );
    if (panel.current === el) menu.value = false;
  }

  return (
    <header className={headerClass}>
      <nav
        className={cn(
          container,
          "flex h-16 items-center justify-between gap-2 sm:gap-4",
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
                "rounded-full px-2 py-2 text-sm font-medium transition-colors xl:px-3",
                muted,
                "hover:bg-brand-500/8 hover:text-[#202124] dark:hover:bg-white/8 dark:hover:text-[#e8eaed]",
                focusRing,
              )}
            >
              {t(`nav.${link.id}`)}
            </a>
          ))}
        </div>

        <div className="flex items-center gap-1 sm:gap-1.5">
          <button
            type="button"
            onClick={() => void toggleTheme()}
            aria-label={themeLabel}
            className={cn(ghostButton, "h-9 w-9 px-0", focusRing)}
          >
            <span
              ref={themeIcon}
              data-theme-icon
              className="grid place-items-center"
            >
              {symbol}{" "}
            </span>
          </button>

          <a
            href={repoUrl}
            target="_blank"
            rel="noreferrer"
            aria-label={t("nav.ariaGithub")}
            className={cn(ghostButton, "h-9 w-9 px-0", focusRing)}
          >
            <GithubIcon className="h-4.5 w-4.5" />
          </a>

          <a
            href="#install"
            className={cn(primaryButton, "h-9 px-4 max-sm:hidden", focusRing)}
          >
            {t("common.getStarted")}
            {icon(icons.arrowRight, "h-4 w-4")}
          </a>

          <button
            type="button"
            onClick={() => {
              if (expanded) void closeMenu();
              else menu.value = true;
            }}
            aria-label={t("nav.ariaMenu")}
            aria-expanded={expanded}
            className={cn(ghostButton, "h-9 w-9 px-0 lg:hidden", focusRing)}
          >
            {expanded ? icon(icons.x, "h-5 w-5") : icon(icons.menu, "h-5 w-5")}
          </button>
        </div>
      </nav>

      {expanded ? (
        <div
          ref={panel}
          data-mobile-menu
          className={cn(
            "max-h-[calc(100dvh-4rem)] overflow-y-auto border-t lg:hidden",
            line,
            glass,
          )}
        >
          <div className={cn(container, "flex flex-col gap-1 py-4")}>
            {navLinks.map((link) => (
              <a
                href={link.href}
                onClick={() => void closeMenu()}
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
              onClick={() => void closeMenu()}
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
