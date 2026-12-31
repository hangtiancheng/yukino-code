import { buttonVariants } from "@/components/ui/button";
import { ArrowRight, Sparkles, Star } from "lucide-react";
import { cn } from "cn";
import {
  INSTALL_METHODS,
  quickCommands,
  REPO_URL,
  VERSION,
  stats,
} from "@/lib/content";
import type { QuickCommandId, StatId } from "@/lib/content";
import { useTranslation } from "react-i18next";
import type { MessageKey } from "@/lib/i18n";
import { CommandBar } from "./ui/command-box";
import { GithubIcon } from "./ui/github-icon";

const QUICK_LABEL_KEY: Record<QuickCommandId, MessageKey> = {
  tui: "hero.quickTui",
  print: "hero.quickPrint",
  remote: "hero.quickRemote",
};

const STAT_LABEL_KEY: Record<StatId, MessageKey> = {
  protocols: "hero.statsProtocols",
  tools: "hero.statsTools",
  modes: "hero.statsModes",
  context: "hero.statsContext",
};

export function Hero({ docsUrl }: { docsUrl: string }) {
  const { t } = useTranslation();
  const install = INSTALL_METHODS[0].command;

  return (
    <section
      id="top"
      className="relative overflow-hidden pt-32 pb-16 sm:pt-40 sm:pb-24"
    >
      <div className="pointer-events-none absolute inset-0" aria-hidden="true">
        <div className="absolute inset-0 bg-grid mask-[radial-gradient(ellipse_65%_55%_at_50%_0%,black,transparent)] bg-size-[56px_56px] [-webkit-mask-image:radial-gradient(ellipse_65%_55%_at_50%_0%,black,transparent)]" />
        <div className="absolute -top-52 left-1/2 h-136 w-5xl -translate-x-1/2 animate-drift rounded-full bg-brand-500/20 blur-[130px] dark:bg-brand-600/25" />
        <div className="absolute top-32 -right-40 size-104 animate-floaty rounded-full bg-accent-400/15 blur-[120px] dark:bg-accent-500/10" />
        <div className="absolute top-64 -left-32 size-88 animate-floaty rounded-full bg-brand-400/15 blur-[120px] [animation-delay:1.5s] dark:bg-brand-500/12" />
      </div>

      <div className="relative docs-container text-center">
        <div className="flex justify-center motion-safe:animate-reveal">
          <a
            href={docsUrl}
            className="group inline-flex flex-wrap items-center justify-center gap-2 rounded-full border border-brand-500/20 bg-brand-500/[0.07] px-3.5 py-1.5 text-xs font-medium text-brand-700 focus-ring backdrop-blur transition-colors hover:border-brand-500/40 hover:bg-brand-500/12 sm:text-[13px] dark:border-brand-300/20 dark:bg-brand-400/9 dark:text-brand-200"
          >
            <Sparkles aria-hidden="true" className="size-3.5" />
            <span className="font-semibold">
              {t("hero.badge", { version: VERSION })}
            </span>
            <span className="opacity-80">{t("hero.badgeNote")}</span>
            <span className="inline-flex items-center gap-1 font-semibold">
              {t("common.readDocs")}
              <ArrowRight
                aria-hidden="true"
                className="size-3 transition-transform group-hover:translate-x-0.5"
              />
            </span>
          </a>
        </div>

        <h1 className="mx-auto mt-8 max-w-4xl text-4xl leading-[1.05] font-semibold tracking-[-0.04em] text-balance text-foreground motion-safe:animate-reveal sm:text-6xl md:text-7xl">
          {t("hero.titleA")}{" "}
          <span className="text-gradient">{t("hero.titleHighlight")}</span>
          <br className="hidden sm:block" /> {t("hero.titleB")}
        </h1>

        <p className="mx-auto mt-6 max-w-2xl text-base leading-relaxed text-pretty text-muted-foreground motion-safe:animate-reveal sm:text-lg">
          {t("hero.subtitle")}
        </p>

        <div className="mx-auto mt-9 max-w-xl motion-safe:animate-reveal">
          <CommandBar command={install} leading="curl" />
        </div>

        <div className="mt-6 flex flex-col items-center justify-center gap-3 motion-safe:animate-reveal sm:flex-row">
          <a
            href="#install"
            className={buttonVariants({ className: "w-full sm:w-auto" })}
          >
            {t("common.getStarted")}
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
            {t("common.starOnGithub")}
            <Star aria-hidden="true" className="size-3.5 text-amber-400" />
          </a>
        </div>

        <ul className="mt-10 flex flex-wrap items-center justify-center gap-2 motion-safe:animate-reveal">
          {quickCommands(t).map((item) => (
            <li
              key={item.id}
              className="flex items-center gap-2 rounded-full border border-border bg-white/60 px-3 py-1.5 font-mono text-[11px] text-muted-foreground backdrop-blur sm:text-xs dark:border-white/8 dark:bg-white/3"
            >
              <span
                className={cn(
                  "size-1.5 rounded-full",
                  item.tone === "brand" && "bg-g-blue",
                  item.tone === "accent" && "bg-g-green",
                  item.tone === "neutral" && "bg-g-yellow",
                )}
              />
              <span className="text-zinc-400 dark:text-zinc-500">
                {item.command}
              </span>
              <span className="text-zinc-300 dark:text-zinc-700">·</span>
              <span className="shrink-0">{t(QUICK_LABEL_KEY[item.id])}</span>
            </li>
          ))}
        </ul>

        <dl className="mx-auto mt-14 grid max-w-3xl grid-cols-2 gap-x-6 gap-y-8 motion-safe:animate-reveal sm:grid-cols-4">
          {stats.map((stat) => (
            <div key={stat.id} className="flex flex-col items-center gap-1">
              <dt className="text-3xl font-semibold tracking-tight text-foreground sm:text-4xl">
                {stat.value}
              </dt>
              <dd className="text-xs font-medium tracking-[0.14em] text-zinc-400 uppercase dark:text-zinc-500">
                {t(STAT_LABEL_KEY[stat.id])}
              </dd>
            </div>
          ))}
        </dl>
      </div>
    </section>
  );
}
