import { buttonVariants } from "@/components/ui/button";
import { ArrowUpRight } from "lucide-react";
import { CopyButton } from "./ui/command-box";
import { INSTALL_METHODS, VERSION, footerColumns } from "@/lib/content";
import { useTranslation } from "react-i18next";
import { GithubIcon } from "./ui/github-icon";
import { Logo } from "./ui/logo";

export function Footer({
  repoUrl,
  npmUrl,
}: {
  repoUrl: string;
  npmUrl: string;
}) {
  const { t } = useTranslation();
  const install = INSTALL_METHODS[0].command;

  return (
    <footer className="relative border-t border-border">
      <div className="docs-container py-14 sm:py-16">
        <div className="grid grid-cols-2 gap-10 sm:grid-cols-3 lg:grid-cols-6">
          <div className="col-span-2 lg:col-span-3">
            <a
              href="#top"
              className="inline-flex rounded-xl focus-ring"
              aria-label={t("nav.ariaHome")}
            >
              <Logo />
            </a>
            <p className="mt-4 max-w-xs text-sm leading-relaxed text-zinc-500 dark:text-zinc-400">
              {t("footer.tagline")}
            </p>
            <div className="mt-6 flex max-w-sm items-center gap-2 rounded-xl border border-border bg-white/70 px-3 py-2 dark:bg-white/2">
              <span className="font-mono text-xs text-brand-500 select-none">
                $
              </span>
              <code className="min-w-0 flex-1 truncate font-mono text-[11px] text-zinc-500 dark:text-zinc-400">
                {install}
              </code>
              <CopyButton value={install} buttonClass="size-7" />
            </div>
            <div className="mt-5 flex items-center gap-2">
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
                href={npmUrl}
                target="_blank"
                rel="noreferrer"
                aria-label="npm"
                className={buttonVariants({
                  variant: "ghost",
                  size: "sm",
                  className: "px-3 font-mono text-xs",
                })}
              >
                npm
              </a>
            </div>
          </div>

          {footerColumns.map((column) => (
            <div key={column.id}>
              <h3 className="text-xs font-semibold tracking-[0.14em] text-foreground uppercase">
                {t(`footer.columns.${column.id}`)}
              </h3>
              <ul className="mt-4 space-y-2.5">
                {column.links.map((link) => (
                  <li key={link.labelKey}>
                    <a
                      href={link.href}
                      target={
                        link.href.startsWith("http") ? "_blank" : undefined
                      }
                      rel={
                        link.href.startsWith("http") ? "noreferrer" : undefined
                      }
                      className="group inline-flex items-center gap-1 text-sm text-zinc-500 transition-colors hover:text-brand-800 dark:text-zinc-400 dark:hover:text-white"
                    >
                      {t(link.labelKey)}
                      {link.href.startsWith("http") ? (
                        <span className="opacity-0 transition-opacity group-hover:opacity-100">
                          <ArrowUpRight aria-hidden="true" className="size-3" />
                        </span>
                      ) : null}
                    </a>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </div>

        <div className="mt-12 flex flex-col items-start justify-between gap-4 border-t border-border pt-6 text-xs text-zinc-400 sm:flex-row sm:items-center dark:text-zinc-500">
          <p>{t("footer.copyright", { year: new Date().getFullYear() })}</p>
          <p className="inline-flex items-center gap-2">
            <span className="size-1.5 rounded-full bg-accent-500" />
            {t("footer.builtFor", { version: VERSION })}
          </p>
        </div>
      </div>
    </footer>
  );
}
