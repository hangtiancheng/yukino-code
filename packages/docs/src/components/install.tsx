import { buttonVariants } from "@/components/ui/button";
import { ArrowRight, Check, Download, Star } from "lucide-react";
import { CopyButton } from "./ui/command-box";
import { Reveal } from "./ui/reveal";
import { cn } from "cn";
import {
  DOCS_URL,
  INSTALL_METHODS,
  quickCommands,
  REPO_URL,
  VERSION,
} from "@/lib/content";
import type { QuickCommandId } from "@/lib/content";
import { useTranslation } from "react-i18next";
import type { MessageKey } from "@/lib/i18n";
import { GithubIcon } from "./ui/github-icon";
import { Section, SectionHeader } from "./ui/section";

const QUICK_LABEL_KEY: Record<QuickCommandId, MessageKey> = {
  tui: "hero.quickTui",
  print: "hero.quickPrint",
  remote: "hero.quickRemote",
};

export function Install() {
  const { t } = useTranslation();
  return (
    <Section id="install" className="overflow-hidden">
      <div className="pointer-events-none absolute inset-0" aria-hidden="true">
        <div className="absolute inset-0 bg-grid bg-size-[56px_56px] opacity-60" />
        <div className="absolute top-10 left-1/2 h-104 w-208 -translate-x-1/2 rounded-full bg-brand-500/15 blur-[130px] dark:bg-brand-600/20" />
      </div>

      <SectionHeader
        eyebrow={t("install.eyebrow")}
        title={
          <>
            {t("install.titleA")}{" "}
            <span className="text-gradient">{t("install.titleHighlight")}</span>
          </>
        }
        description={t("install.description")}
      />

      <Reveal delay={0.08} className="relative docs-container mt-12">
        <div className="group/install mx-auto max-w-3xl rounded-3xl border border-border bg-white/80 p-6 shadow-card backdrop-blur-xl sm:p-8 dark:bg-white/3 dark:shadow-none">
          <div className="flex flex-wrap items-center gap-2">
            {INSTALL_METHODS.map((method, index) => (
              <div className="group contents" key={method.id}>
                <label className="relative cursor-pointer rounded-full px-4 py-2 text-sm font-medium text-zinc-500 transition-colors hover:bg-brand-500/10 has-checked:bg-brand-600 has-checked:text-white has-focus-visible:ring-2 has-focus-visible:ring-brand-500 dark:text-zinc-400 dark:has-checked:bg-brand-300 dark:has-checked:text-brand-950">
                  <input
                    type="radio"
                    className="sr-only"
                    name="install"
                    defaultChecked={index === 0}
                    value={method.id}
                  />
                  {method.label}
                </label>
                <span className="order-1 ml-auto hidden text-xs text-zinc-400 sm:group-has-checked:block">
                  {t(`install.methods.${method.id}.hint`)}
                </span>
                <div className="order-2 mt-3 hidden w-full min-w-0 group-has-checked:block">
                  <div
                    data-command-panel
                    className="flex items-center gap-3 rounded-2xl border border-brand-950/10 bg-brand-50/70 p-4 motion-safe:animate-reveal dark:border-white/10 dark:bg-card"
                  >
                    <span className="hidden font-mono text-sm text-brand-600 select-none sm:block dark:text-brand-400">
                      $
                    </span>
                    <code className="min-w-0 flex-1 overflow-x-auto font-mono text-[13px] whitespace-nowrap text-zinc-700 dark:text-zinc-100">
                      {method.command}
                    </code>
                    <CopyButton
                      value={method.command}
                      buttonClass="hover:bg-brand-500/15 hover:text-brand-950 dark:hover:bg-white/10 dark:hover:text-white"
                    />
                  </div>
                </div>
              </div>
            ))}
          </div>

          <div className="mt-6 grid grid-cols-1 gap-3 sm:grid-cols-3">
            {quickCommands(t).map((item) => (
              <div
                key={item.id}
                className="rounded-xl border border-border bg-white/70 px-4 py-3 dark:bg-white/2"
              >
                <div className="flex items-center gap-2">
                  <span
                    className={cn(
                      "size-1.5 rounded-full",
                      item.tone === "brand" && "bg-brand-500",
                      item.tone === "accent" && "bg-accent-400",
                      item.tone === "neutral" && "bg-zinc-400 dark:bg-zinc-600",
                    )}
                  />
                  <span className="text-xs font-semibold text-foreground">
                    {t(QUICK_LABEL_KEY[item.id])}
                  </span>
                </div>
                <code className="mt-2 block truncate font-mono text-[11px] text-zinc-500 dark:text-zinc-400">
                  {item.command}
                </code>
              </div>
            ))}
          </div>

          <div className="mt-7 flex flex-col gap-3 sm:flex-row sm:items-center">
            <a
              href={`${REPO_URL}#installation`}
              target="_blank"
              rel="noreferrer"
              className={buttonVariants({ className: "w-full sm:w-auto" })}
            >
              <Download aria-hidden="true" className="size-4" />
              {t("install.installCta")}
            </a>
            <a
              href={DOCS_URL}
              className={buttonVariants({
                variant: "outline",
                className: "w-full sm:w-auto",
              })}
            >
              {t("common.readDocs")}
              <ArrowRight aria-hidden="true" className="size-4" />
            </a>
            <a
              href={REPO_URL}
              target="_blank"
              rel="noreferrer"
              className={buttonVariants({
                variant: "outline",
                className: "w-full sm:w-auto",
              })}
            >
              <GithubIcon className="size-4" />
              {t("common.github")}
              <Star aria-hidden="true" className="size-3.5 text-g-yellow" />
            </a>
          </div>

          <ul className="mt-6 flex flex-wrap items-center gap-x-6 gap-y-2 text-xs text-zinc-400 dark:text-zinc-500">
            <li className="inline-flex items-center gap-1.5">
              <Check aria-hidden="true" className="size-3.5 text-accent-600" />
              <span className="group-has-[input[value=go]:checked]/install:hidden">
                {t("install.checks.node")}
              </span>
              <span className="hidden group-has-[input[value=go]:checked]/install:inline">
                {t("install.checks.go")}
              </span>
            </li>
            <li className="inline-flex items-center gap-1.5">
              <Check aria-hidden="true" className="size-3.5 text-accent-600" />
              {t("install.checks.platforms")}
            </li>
            <li className="inline-flex items-center gap-1.5">
              <Check aria-hidden="true" className="size-3.5 text-accent-600" />
              {t("install.checks.license", { version: VERSION })}
            </li>
          </ul>
        </div>
      </Reveal>

      <Reveal delay={0.12} className="relative docs-container mt-16">
        <div className="relative overflow-hidden rounded-3xl border border-brand-500/15 bg-brand-50 px-6 py-12 text-center sm:px-12 sm:py-16 dark:border-transparent dark:bg-white/4">
          <div
            className="pointer-events-none absolute inset-0"
            aria-hidden="true"
          >
            <div className="absolute -top-24 left-1/2 h-72 w-160 -translate-x-1/2 rounded-full bg-brand-500/20 blur-[110px] dark:bg-brand-500/25" />
            <div className="absolute right-0 -bottom-24 size-64 rounded-full bg-accent-500/15 blur-[110px] dark:bg-accent-500/20" />
          </div>
          <div className="relative">
            <h2 className="text-3xl font-semibold tracking-[-0.03em] text-foreground sm:text-4xl">
              {t("install.ctaTitle")}
            </h2>
            <p className="mx-auto mt-4 max-w-xl text-sm text-zinc-600 sm:text-base dark:text-zinc-400">
              {t("install.ctaBody")}
            </p>
            <div className="mt-8 flex flex-col items-center justify-center gap-3 sm:flex-row">
              <a
                href="#top"
                className={buttonVariants({ className: "w-full sm:w-auto" })}
              >
                {t("common.getStarted")}
                <ArrowRight aria-hidden="true" className="size-4" />
              </a>
              <a
                href={DOCS_URL}
                className={buttonVariants({
                  variant: "outline",
                  className: "w-full sm:w-auto",
                })}
              >
                {t("common.viewDocs")}
              </a>
            </div>
          </div>
        </div>
      </Reveal>
    </Section>
  );
}
