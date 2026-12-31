import { Card } from "@/components/ui/card";
import { Reveal } from "./ui/reveal";
import { cn } from "cn";
import { runModes, type RunModeId } from "@/lib/content";
import { useTranslation } from "react-i18next";
import { Section, SectionHeader } from "./ui/section";

const modeDetails: Record<RunModeId, string> = {
  tui: "#ref-interactive-ui-mode",
  print: "#ref-print-mode-non-interactive",
  remote: "#ref-remote-mode-browser-and-mobile",
  acp: "#ref-agent-client-protocol",
  rpc: "#ref-stdio-rpc",
  a2a: "#ref-a2a-mode-agent2agent-server",
};

export function Modes() {
  const { t } = useTranslation();
  return (
    <Section id="modes" className="bg-brand-50/50 dark:bg-white/1.5">
      <SectionHeader
        eyebrow={t("modes.eyebrow")}
        title={
          <>
            {t("modes.titleA")}
            <br className="hidden sm:block" /> {t("modes.titleHighlight")}
          </>
        }
        description={t("modes.description")}
      />

      <div className="docs-container mt-14 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {runModes.map((mode, index) => (
          <Reveal key={mode.id} delay={(index % 3) * 0.06}>
            <Card interactive className="group relative h-full p-6 sm:p-7">
              <div className="flex items-start justify-between gap-4">
                <span
                  className={cn(
                    "grid size-11 place-items-center rounded-xl",
                    mode.default
                      ? "bg-brand-500/12 text-brand-600 dark:bg-brand-400/12 dark:text-brand-300"
                      : "bg-[#f1f3f4] text-[#3c4043] dark:bg-white/[0.06] dark:text-[#e8eaed]",
                  )}
                >
                  <mode.icon aria-hidden="true" className="size-5" />
                </span>
                {mode.default ? (
                  <span className="inline-flex items-center gap-1.5 rounded-full border border-brand-950/8 bg-brand-50/60 px-2.5 py-1 text-[11px] font-medium text-zinc-600 dark:border-white/8 dark:bg-white/3 dark:text-zinc-400">
                    <span className="size-1.5 rounded-full bg-brand-500" />
                    {t("modes.defaultChip")}
                  </span>
                ) : null}
              </div>

              <h3 className="mt-5 text-lg font-semibold tracking-[-0.02em] text-foreground">
                {t(`modes.items.${mode.id}.tagline`)}
              </h3>

              <code className="mt-3 inline-block max-w-full rounded-lg border border-brand-950/8 bg-brand-50/60 px-2.5 py-1.5 font-mono text-[11px] break-words text-zinc-600 dark:border-white/8 dark:bg-white/3 dark:text-zinc-400">
                <span className="mr-1.5 text-brand-500">$</span>
                {mode.command}
              </code>

              <p className="mt-3 text-sm leading-relaxed text-muted-foreground">
                {t(`modes.items.${mode.id}.description`)}
              </p>

              <a
                href={modeDetails[mode.id]}
                aria-label={t("modes.readReference", {
                  mode: t(`modes.items.${mode.id}.tagline`),
                })}
                className="mt-4 inline-block text-sm font-medium text-brand-700 underline-offset-4 hover:underline dark:text-brand-300"
              >
                {t("common.readDocs")}
              </a>

              <div className="pointer-events-none absolute inset-x-0 bottom-0 h-px border-border" />
            </Card>
          </Reveal>
        ))}
      </div>
    </Section>
  );
}
