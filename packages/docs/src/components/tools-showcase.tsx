import { Badge } from "@/components/ui/badge";
import { CommandIcon } from "lucide-react";
import { Reveal } from "./ui/reveal";
import { cn } from "cn";
import { slashCommands, tools } from "@/lib/content";
import type { ToolItem } from "@/lib/content";
import { useTranslation } from "react-i18next";
import { Section, SectionHeader } from "./ui/section";

const GROUPS: Array<ToolItem["group"]> = [
  "Files",
  "Shell",
  "Search",
  "Orchestrate",
  "Teams",
  "Integrate",
];

function Marquee({ items, reverse }: { items: string[]; reverse?: boolean }) {
  const doubled = [...items, ...items];
  return (
    <div
      aria-hidden="true"
      className="flex overflow-hidden mask-[linear-gradient(to_right,transparent,black_10%,black_90%,transparent)] [-webkit-mask-image:linear-gradient(to_right,transparent,black_10%,black_90%,transparent)]"
    >
      <div
        className={cn(
          "flex w-max shrink-0 items-center gap-3 pr-3",
          reverse
            ? "animate-marquee-slow [animation-direction:reverse]"
            : "animate-marquee",
        )}
      >
        {doubled.map((name, index) => (
          <span
            key={index}
            className="inline-flex items-center gap-2 rounded-xl border border-brand-950/8 bg-white px-3.5 py-2 font-mono text-xs text-zinc-600 dark:border-white/8 dark:bg-white/3 dark:text-zinc-400"
          >
            <span className="size-1.5 rounded-full bg-brand-500/70" />
            {name}
          </span>
        ))}
      </div>
    </div>
  );
}

export function ToolsShowcase() {
  const { t } = useTranslation();
  const names = tools.map((tool) => tool.name);
  const half = Math.ceil(names.length / 2);

  return (
    <Section id="tools" className="bg-brand-50/50 dark:bg-white/1.5">
      <SectionHeader
        eyebrow={t("tools.eyebrow")}
        title={
          <>
            {t("tools.titleA")}{" "}
            <span className="text-brand-500">{t("tools.titleHighlight")}</span>
          </>
        }
        description={t("tools.description")}
      />

      <Reveal delay={0.08} className="mt-12 space-y-3">
        <Marquee items={names.slice(0, half)} />
        <Marquee items={names.slice(half)} reverse />
      </Reveal>

      <div className="docs-container mt-14 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6">
        {GROUPS.map((group, index) => (
          <Reveal key={index} delay={index * 0.05}>
            <div className="h-full rounded-2xl border border-border bg-white p-5 dark:bg-white/2">
              <h3 className="text-sm font-semibold text-foreground">
                {t(`tools.groups.${group}`)}
              </h3>
              <ul className="mt-4 space-y-2">
                {tools
                  .filter((tool) => tool.group === group)
                  .map((tool) => (
                    <li key={tool.name} className="flex items-center gap-2">
                      <tool.icon
                        aria-hidden="true"
                        className="size-3.5 shrink-0 text-brand-500 dark:text-brand-400"
                      />
                      <span className="font-mono text-xs text-zinc-600 dark:text-zinc-400">
                        {tool.name}
                      </span>
                    </li>
                  ))}
              </ul>
            </div>
          </Reveal>
        ))}
      </div>

      <Reveal delay={0.1} className="docs-container mt-14">
        <div className="rounded-2xl border border-border bg-white p-6 sm:p-8 dark:bg-white/2">
          <div className="flex items-center gap-3">
            <span className="grid size-10 place-items-center rounded-xl bg-brand-500/12 text-brand-600 dark:bg-brand-400/12 dark:text-brand-300">
              <CommandIcon aria-hidden="true" className="size-5" />
            </span>
            <div>
              <h3 className="text-base font-semibold text-foreground">
                {t("tools.slashTitle")}
              </h3>
              <p className="text-sm text-muted-foreground">
                {t("tools.slashDescription")}
              </p>
            </div>
          </div>
          <div className="mt-5 flex flex-wrap gap-2">
            {slashCommands.map((command, index) => (
              <Badge
                variant="outline"
                key={index}
                className="text-[11px]"
                title={t(`tools.commands.${command}`)}
              >
                /{command}
              </Badge>
            ))}
          </div>
        </div>
      </Reveal>
    </Section>
  );
}
