import type { Child, JSX } from "@yukino.js/backbone";
import { Reveal } from "./ui/reveal";
import { cn } from "@/lib/cn";
import {
  agentCards,
  features,
  observabilityList,
  permissionModes,
  providerList,
  tools,
} from "@/lib/content";
import type { Feature, ObsBadge } from "@/lib/content";
import { icon } from "@/lib/icon";
import { icons } from "@/lib/icons";
import type { MessageKey } from "@/lib/i18n";
import { t } from "@/lib/i18n";
import {
  card,
  cardHover,
  chip,
  container,
  heading,
  line,
  muted,
} from "@/lib/styles";
import { Section, SectionHeader } from "./ui/section";

function SpotlightCard({
  children,
  className,
}: {
  children?: Child;
  className?: string;
}) {
  const onMove: JSX.MouseEventHandler<HTMLDivElement> = (event) => {
    const el = event.currentTarget;
    const rect = el.getBoundingClientRect();
    el.style.setProperty("--spot-x", `${event.clientX - rect.left}px`);
    el.style.setProperty("--spot-y", `${event.clientY - rect.top}px`);
  };

  return (
    <div
      onMouseMove={onMove}
      className={cn(
        "group relative overflow-hidden",
        card,
        cardHover,
        className,
      )}
    >
      <div className="pointer-events-none absolute inset-0 bg-[radial-gradient(260px_circle_at_var(--spot-x,50%)_var(--spot-y,50%),rgba(66,133,244,0.13),transparent_70%)] opacity-0 transition-opacity duration-300 group-hover:opacity-100" />
      <div className="relative h-full">{children}</div>
    </div>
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
  if (kind === "providers") {
    return (
      <div className="mt-6 flex flex-wrap gap-2">
        {providerList.map((provider) => (
          <span
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg border border-brand-950/8 bg-brand-50/60 px-2.5 py-1.5 font-mono text-[11px] text-zinc-600 dark:border-white/8 dark:bg-white/3 dark:text-zinc-400",
            )}
          >
            <span className="h-1.5 w-1.5 rounded-full bg-brand-500" />
            {provider.name}
          </span>
        ))}
      </div>
    );
  }

  if (kind === "tools") {
    return (
      <div className="mt-6 flex flex-wrap gap-2">
        {tools.slice(0, 6).map((tool) => (
          <span className={chip}>
            {icon(tool.icon, "text-brand-500 h-3 w-3")}
            {tool.name}
          </span>
        ))}
        <span className={chip}>+{tools.length - 6}</span>
      </div>
    );
  }

  if (kind === "sandbox") {
    return (
      <div className="mt-6 flex flex-wrap gap-2">
        {permissionModes.map((mode) => (
          <span className={chip}>
            {icon(icons.shieldCheck, "text-brand-500 h-3 w-3")}
            {mode.mode}
          </span>
        ))}
      </div>
    );
  }

  if (kind === "obs") {
    return (
      <div className="mt-6 flex flex-wrap gap-2">
        {observabilityList.map((backend) => (
          <span
            className={cn(
              "inline-flex items-center gap-1.5 rounded-lg border border-brand-950/8 bg-brand-50/60 px-2.5 py-1.5 font-mono text-[11px] text-zinc-600 dark:border-white/8 dark:bg-white/3 dark:text-zinc-400",
            )}
          >
            <span className="h-1.5 w-1.5 rounded-full bg-brand-500" />
            {backend.name}
            <span className="text-zinc-400 dark:text-zinc-500">
              {t(OBS_DETAIL_KEY[backend.id])}
            </span>
          </span>
        ))}
      </div>
    );
  }

  return (
    <div className="mt-6 flex flex-wrap gap-2">
      {agentCards.map((agent) => (
        <span className="inline-flex items-center gap-1.5 rounded-full border border-brand-950/8 bg-white px-2.5 py-1 text-[11px] font-medium text-zinc-700 dark:border-white/8 dark:bg-white/3 dark:text-zinc-300">
          {icon(agent.icon, "text-brand-500 h-3 w-3")}
          {agent.name}
        </span>
      ))}
      <span className="inline-flex items-center gap-1.5 rounded-full border border-brand-950/8 bg-white px-2.5 py-1 text-[11px] font-medium text-zinc-700 dark:border-white/8 dark:bg-white/3 dark:text-zinc-300">
        {icon(icons.bot, "text-accent-500 h-3 w-3")}
        {t("features.teammates")}
      </span>
    </div>
  );
}

export function Features() {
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

      <div
        className={cn(
          container,
          "mt-14 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3",
        )}
      >
        {features.map((feature, index) => (
          <Reveal
            delay={(index % 3) * 0.06}
            className={cn(feature.span === "wide" && "lg:col-span-2")}
          >
            <SpotlightCard className="h-full p-6 sm:p-7">
              <div className="flex items-start justify-between gap-4">
                <span
                  className={cn(
                    "grid h-11 w-11 place-items-center rounded-xl",
                    ACCENT_TILE[feature.accent ?? "brand"],
                  )}
                >
                  {icon(feature.icon, "h-5 w-5")}
                </span>
                <span className="opacity-0 transition-opacity duration-300 group-hover:opacity-100">
                  {icon(
                    icons.sparkle,
                    "h-4 w-4 text-brand-400/60 dark:text-zinc-600",
                  )}
                </span>
              </div>
              <h3
                className={cn(
                  "mt-5 text-lg font-semibold tracking-[-0.02em]",
                  heading,
                )}
              >
                {t(`features.items.${feature.id}.title`)}
              </h3>
              <p className={cn("mt-2.5 text-sm leading-relaxed", muted)}>
                {t(`features.items.${feature.id}.description`)}
              </p>
              {feature.decor ? <Decor kind={feature.decor} /> : null}
            </SpotlightCard>
          </Reveal>
        ))}
      </div>

      <Reveal delay={0.1} className={cn(container, "mt-4")}>
        <div
          className={cn(
            "flex flex-col items-start justify-between gap-4 rounded-2xl border bg-brand-50/60 px-6 py-5 sm:flex-row sm:items-center dark:bg-white/2",
            line,
          )}
        >
          <div className="flex items-center gap-3">
            <span className="grid h-9 w-9 place-items-center rounded-lg bg-brand-700 text-white dark:bg-brand-300 dark:text-brand-950">
              {icon(icons.sparkle, "h-4 w-4")}
            </span>
            <p className={cn("text-sm", muted)}>{t("features.footnote")}</p>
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
