import { Reveal } from "./ui/reveal";
import { shortcuts, workflowSteps } from "@/lib/content";
import { useTranslation } from "react-i18next";
import { Section, SectionHeader } from "./ui/section";

export function Workflow() {
  const { t } = useTranslation();
  return (
    <Section id="workflow">
      <SectionHeader
        eyebrow={t("workflow.eyebrow")}
        title={
          <>
            {t("workflow.titleA")}{" "}
            <span className="text-gradient">
              {t("workflow.titleHighlight")}
            </span>
          </>
        }
        description={t("workflow.description")}
      />

      <div className="docs-container mt-16">
        <div className="relative grid grid-cols-1 gap-y-10 sm:grid-cols-2 sm:gap-x-8 lg:grid-cols-4">
          <div
            className="pointer-events-none absolute inset-x-0 top-6 hidden h-px bg-linear-to-r from-transparent via-brand-500/40 to-transparent lg:block"
            aria-hidden="true"
          />
          {workflowSteps.map((step, index) => (
            <Reveal key={index} delay={index * 0.08} className="relative">
              <div className="flex flex-col">
                <div className="flex items-center gap-3">
                  <span className="relative grid size-12 place-items-center rounded-2xl border border-brand-950/8 bg-white shadow-soft dark:border-white/8 dark:bg-card dark:shadow-none">
                    <step.icon
                      aria-hidden="true"
                      className="size-5 text-brand-500 dark:text-brand-400"
                    />
                    <span className="absolute -top-2 -right-2 grid size-6 place-items-center rounded-full bg-brand-700 font-mono text-[10px] font-semibold text-white dark:bg-brand-300 dark:text-brand-950">
                      {step.step}
                    </span>
                  </span>
                </div>
                <h3 className="mt-5 text-base font-semibold tracking-[-0.02em] text-foreground">
                  {t(`workflow.steps.${step.id}.title`)}
                </h3>
                <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                  {t(`workflow.steps.${step.id}.description`)}
                </p>
              </div>
            </Reveal>
          ))}
        </div>

        <Reveal delay={0.12} className="mt-14">
          <div className="grid grid-cols-1 gap-6 rounded-2xl border border-border bg-brand-50/60 p-6 sm:grid-cols-3 sm:p-8 dark:bg-white/2">
            <div className="sm:col-span-1">
              <p className="text-sm font-semibold text-foreground">
                {t("workflow.interruptTitle")}
              </p>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                {t("workflow.interruptBody")}
              </p>
            </div>
            <dl className="grid grid-cols-1 gap-4 sm:col-span-2 sm:grid-cols-3">
              {shortcuts.map((shortcut, index) => (
                <div
                  key={index}
                  className="rounded-xl border border-border bg-white px-4 py-3 dark:bg-white/2"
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
