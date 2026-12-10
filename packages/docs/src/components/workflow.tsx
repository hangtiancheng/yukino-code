import { Reveal } from "./ui/reveal";
import { cn } from "@/lib/cn";
import { shortcuts, workflowSteps } from "@/lib/content";
import { t } from "@/lib/i18n";
import { icon } from "@/lib/icon";
import { container, gradientText, heading, line, muted } from "@/lib/styles";
import { Section, SectionHeader } from "./ui/section";

export function Workflow() {
  return (
    <Section id="workflow">
      <SectionHeader
        eyebrow={t("workflow.eyebrow")}
        title={
          <>
            {t("workflow.titleA")}{" "}
            <span className={gradientText}>{t("workflow.titleHighlight")}</span>
          </>
        }
        description={t("workflow.description")}
      />

      <div className={cn(container, "mt-16")}>
        <div className="relative grid grid-cols-1 gap-y-10 sm:grid-cols-2 sm:gap-x-8 lg:grid-cols-4">
          <div
            className="pointer-events-none absolute inset-x-0 top-6 hidden h-px bg-linear-to-r from-transparent via-brand-500/40 to-transparent lg:block"
            aria-hidden="true"
          />
          {workflowSteps.map((step, index) => (
            <Reveal delay={index * 0.08} className="relative">
              <div className="flex flex-col">
                <div className="flex items-center gap-3">
                  <span className="relative grid h-12 w-12 place-items-center rounded-2xl border border-brand-950/8 bg-white shadow-soft dark:border-white/8 dark:bg-[#1e1f20] dark:shadow-none">
                    {icon(
                      step.icon,
                      "text-brand-500 dark:text-brand-400 h-5 w-5",
                    )}
                    <span className="absolute -top-2 -right-2 grid h-6 w-6 place-items-center rounded-full bg-brand-700 font-mono text-[10px] font-semibold text-white dark:bg-brand-300 dark:text-brand-950">
                      {step.step}
                    </span>
                  </span>
                </div>
                <h3
                  className={cn(
                    "mt-5 text-base font-semibold tracking-[-0.02em]",
                    heading,
                  )}
                >
                  {t(`workflow.steps.${step.id}.title`)}
                </h3>
                <p className={cn("mt-2 text-sm leading-relaxed", muted)}>
                  {t(`workflow.steps.${step.id}.description`)}
                </p>
              </div>
            </Reveal>
          ))}
        </div>

        <Reveal delay={0.12} className="mt-14">
          <div
            className={cn(
              "grid grid-cols-1 gap-6 rounded-2xl border bg-brand-50/60 p-6 sm:grid-cols-3 sm:p-8 dark:bg-white/2",
              line,
            )}
          >
            <div className="sm:col-span-1">
              <p className={cn("text-sm font-semibold", heading)}>
                {t("workflow.interruptTitle")}
              </p>
              <p className={cn("mt-2 text-sm leading-relaxed", muted)}>
                {t("workflow.interruptBody")}
              </p>
            </div>
            <dl className="grid grid-cols-1 gap-4 sm:col-span-2 sm:grid-cols-3">
              {shortcuts.map((shortcut) => (
                <div
                  className={cn(
                    "rounded-xl border bg-white px-4 py-3 dark:bg-white/2",
                    line,
                  )}
                >
                  <dt className="font-mono text-xs font-semibold text-brand-600 dark:text-brand-300">
                    {shortcut.term}
                  </dt>
                  <dd className="mt-1 text-xs text-zinc-500 dark:text-zinc-400">
                    {t(`workflow.shortcuts.${shortcut.id}`)}
                  </dd>
                </div>
              ))}
            </dl>
          </div>
        </Reveal>
      </div>
    </Section>
  );
}
