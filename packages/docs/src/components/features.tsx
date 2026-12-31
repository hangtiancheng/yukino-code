import { Card } from "@/components/ui/card";
import { Badge } from "@/components/ui/badge";
import { Bot, ShieldCheck, Sparkle } from "lucide-react";
import type { ReactNode } from "react";
import { Reveal } from "./ui/reveal";
import { cn } from "cn";
import {
  agentCards,
  features,
  observabilityList,
  permissionModes,
  providerList,
  tools,
} from "@/lib/content";
import type { Feature, ObsBadge } from "@/lib/content";
import type { MessageKey } from "@/lib/i18n";
import { useTranslation } from "react-i18next";
import { Section, SectionHeader } from "./ui/section";

function SpotlightCard({
  children,
  className,
}: {
  children?: ReactNode;
  className?: string;
}) {
  return (
    <Card
      interactive
      data-spotlight
      className={cn("group relative", className)}
    >
      <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(260px_circle_at_var(--spot-x,50%)_var(--spot-y,50%),rgba(66,133,244,0.13),transparent_70%)] opacity-0 transition-opacity duration-300 group-hover:opacity-100" />
      <div className="relative h-full">{children}</div>
    </Card>
  );
}

const ACCENT_TILE: Record<NonNullable<Feature["accent"]>, string> = {
  brand:
    "bg-brand-500/12 text-brand-600 dark:bg-brand-400/12 dark:text-brand-300",
  accent:
    "bg-accent-500/12 text-accent-600 dark:bg-accent-400/12 dark:text-accent-300",
  neutral:
    "bg-[#f1f3f4] text-[#3c4043] dark:bg-white/[0.06] dark:text-[#e8eaed]",
};

const OBS_DETAIL_KEY: Record<ObsBadge["id"], MessageKey> = {
  otel: "common.obsOtel",
  langfuse: "common.obsLangfuse",
  sentry: "common.obsSentry",
};

function Decor({ kind }: { kind: NonNullable<Feature["decor"]> }) {
  const { t } = useTranslation();
  if (kind === "providers") {
    return (
      <div className="mt-6 flex flex-wrap gap-2">
        {providerList.map((provider, index) => (
          <Badge variant="secondary" key={index}>
            <span className="size-1.5 rounded-full bg-brand-500" />
            {provider.name}
          </Badge>
        ))}
      </div>
    );
  }

  if (kind === "tools") {
    return (
      <div className="mt-6 flex flex-wrap gap-2">
        {tools.slice(0, 6).map((tool) => (
          <Badge variant="outline" key={tool.name}>
            <tool.icon aria-hidden="true" className="size-3 text-brand-500" />
            {tool.name}
          </Badge>
        ))}
        <Badge variant="outline">+{tools.length - 6}</Badge>
      </div>
    );
  }

  if (kind === "sandbox") {
    return (
      <div className="mt-6 flex flex-wrap gap-2">
        {permissionModes.map((mode) => (
          <Badge variant="outline" key={mode.id}>
            <ShieldCheck aria-hidden="true" className="size-3 text-brand-500" />
            {mode.mode}
          </Badge>
        ))}
      </div>
    );
  }

  if (kind === "obs") {
    return (
      <div className="mt-6 flex flex-wrap gap-2">
        {observabilityList.map((backend, index) => (
          <Badge variant="secondary" key={index}>
            <span className="size-1.5 rounded-full bg-brand-500" />
            {backend.name}
            <span className="text-zinc-400 dark:text-zinc-500">
              {t(OBS_DETAIL_KEY[backend.id])}
            </span>
          </Badge>
        ))}
      </div>
    );
  }

  return (
    <div className="mt-6 flex flex-wrap gap-2">
      {agentCards.map((agent) => (
        <span
          key={agent.id}
          className="inline-flex items-center gap-1.5 rounded-full border border-brand-950/8 bg-white px-2.5 py-1 text-[11px] font-medium text-zinc-700 dark:border-white/8 dark:bg-white/3 dark:text-zinc-300"
        >
          <agent.icon aria-hidden="true" className="size-3 text-brand-500" />
          {agent.name}
        </span>
      ))}
      <span className="inline-flex items-center gap-1.5 rounded-full border border-brand-950/8 bg-white px-2.5 py-1 text-[11px] font-medium text-zinc-700 dark:border-white/8 dark:bg-white/3 dark:text-zinc-300">
        <Bot aria-hidden="true" className="size-3 text-accent-500" />
        {t("features.teammates")}
      </span>
    </div>
  );
}

export function Features() {
  const { t } = useTranslation();
  return (
    <Section id="features">
      <SectionHeader
        eyebrow={t("features.eyebrow")}
        title={
          <>
            {t("features.titleA")}
            <br className="hidden sm:block" /> {t("features.titleB")}
          </>
        }
        description={t("features.description")}
      />

      <div className="docs-container mt-14 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {features.map((feature, index) => (
          <Reveal
            key={feature.id}
            delay={(index % 3) * 0.06}
            className={cn(feature.span === "wide" && "lg:col-span-2")}
          >
            <SpotlightCard className="h-full p-6 sm:p-7">
              <div className="flex items-start justify-between gap-4">
                <span
                  className={cn(
                    "grid size-11 place-items-center rounded-xl",
                    ACCENT_TILE[feature.accent ?? "brand"],
                  )}
                >
                  <feature.icon aria-hidden="true" className="size-5" />
                </span>
                <span className="opacity-0 transition-opacity duration-300 group-hover:opacity-100">
                  <Sparkle
                    aria-hidden="true"
                    className="size-4 text-brand-400/60 dark:text-zinc-600"
                  />
                </span>
              </div>
              <h3 className="mt-5 text-lg font-semibold tracking-[-0.02em] text-foreground">
                {t(`features.items.${feature.id}.title`)}
              </h3>
              <p className="mt-2.5 text-sm leading-relaxed text-muted-foreground">
                {t(`features.items.${feature.id}.description`)}
              </p>
              {feature.decor ? <Decor kind={feature.decor} /> : null}
            </SpotlightCard>
          </Reveal>
        ))}
      </div>

      <Reveal delay={0.1} className="docs-container mt-4">
        <div className="flex flex-col items-start justify-between gap-4 rounded-2xl border border-border bg-brand-50/60 px-6 py-5 sm:flex-row sm:items-center dark:bg-white/2">
          <div className="flex items-center gap-3">
            <span className="grid size-9 place-items-center rounded-lg bg-brand-700 text-white dark:bg-brand-300 dark:text-brand-950">
              <Sparkle aria-hidden="true" className="size-4" />
            </span>
            <p className="text-sm text-muted-foreground">
              {t("features.footnote")}
            </p>
          </div>
          <a
            href="#tools"
            className="text-sm font-semibold text-brand-600 transition-colors hover:text-brand-500 dark:text-brand-300 dark:hover:text-brand-200"
          >
            {t("features.exploreTools")}
          </a>
        </div>
      </Reveal>
    </Section>
  );
}
