import { Button, buttonVariants } from "@/components/ui/button";
import { ArrowRight, MenuIcon, Moon, Sun, X } from "lucide-react";
import { navLinks } from "@/lib/content";
import { useTranslation } from "react-i18next";
import { GithubIcon } from "./ui/github-icon";
import { Logo } from "./ui/logo";

export function Navbar({ repoUrl }: { repoUrl: string }) {
  const { t } = useTranslation();
  return (
    <header
      data-navbar
      className="fixed inset-x-0 top-0 z-50 border-b border-transparent transition-all duration-300 data-scrolled:border-border data-scrolled:bg-background/90 data-scrolled:shadow-sm data-scrolled:backdrop-blur-xl"
    >
      <nav className="docs-container flex h-16 items-center justify-between gap-2 sm:gap-4">
        <a
          href="#top"
          className="rounded-xl focus-ring"
          aria-label={t("nav.ariaHome")}
        >
          <Logo />
        </a>

        <div className="hidden items-center gap-0.5 lg:flex">
          {navLinks.map((link) => (
            <a
              key={link.id}
              href={link.href}
              className="rounded-full px-2 py-2 text-sm font-medium text-muted-foreground focus-ring transition-colors hover:bg-brand-500/8 hover:text-foreground xl:px-3 dark:hover:bg-white/8"
            >
              {t(`nav.${link.id}`)}
            </a>
          ))}
        </div>

        <div className="flex items-center gap-1 sm:gap-1.5">
          <Button
            variant="ghost"
            size="icon"
            type="button"
            data-theme-toggle
            data-light={t("nav.ariaThemeToLight")}
            data-dark={t("nav.ariaThemeToDark")}
            aria-label={t("nav.ariaThemeToDark")}
            className="no-js:hidden"
          >
            <Sun aria-hidden="true" className="hidden size-4 dark:block" />
            <Moon aria-hidden="true" className="size-4 dark:hidden" />
          </Button>

          <a
            href={repoUrl}
            target="_blank"
            rel="noreferrer"
            aria-label={t("nav.ariaGithub")}
            className={buttonVariants({ variant: "ghost", size: "icon" })}
          >
            <GithubIcon className="size-4.5" />
          </a>

          <a
            href="#install"
            className={buttonVariants({
              size: "sm",
              className: "max-sm:hidden",
            })}
          >
            {t("common.getStarted")}
            <ArrowRight aria-hidden="true" className="size-4" />
          </a>

          <Button
            variant="ghost"
            size="icon"
            type="button"
            data-menu-toggle
            aria-controls="mobile-menu"
            aria-label={t("nav.ariaMenu")}
            aria-expanded="false"
            className="group lg:hidden no-js:hidden"
          >
            <X
              aria-hidden="true"
              className="hidden size-5 group-aria-expanded:block"
            />
            <MenuIcon
              aria-hidden="true"
              className="size-5 group-aria-expanded:hidden"
            />
          </Button>
        </div>
      </nav>

      <div
        id="mobile-menu"
        hidden
        data-mobile-menu
        className="max-h-[calc(100dvh-4rem)] overflow-y-auto border-t border-border bg-background/80 backdrop-blur-xl lg:hidden"
      >
        <div className="docs-container flex flex-col gap-1 py-4">
          {navLinks.map((link) => (
            <a
              key={link.id}
              href={link.href}
              className="rounded-xl px-3 py-2.5 text-base font-medium text-foreground transition-colors hover:bg-brand-50/80 dark:hover:bg-white/8"
            >
              {t(`nav.${link.id}`)}
            </a>
          ))}
          <a
            href="#install"
            className={buttonVariants({ className: "mt-2 w-full" })}
          >
            {t("common.getStarted")}
            <ArrowRight aria-hidden="true" className="size-4" />
          </a>
        </div>
      </div>
    </header>
  );
}
