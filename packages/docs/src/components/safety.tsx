import { Card } from "@/components/ui/card";
import {
  GitBranch,
  HardDrive,
  ListTree,
  LockIcon,
  ShieldAlert,
  ShieldCheck,
  Wrench,
  Zap,
  type LucideIcon,
} from "lucide-react";
import { Reveal } from "./ui/reveal";
import { cn } from "cn";
import { permissionModes } from "@/lib/content";
import type { PermissionModeId } from "@/lib/content";
import { useTranslation } from "react-i18next";
import type { MessageKey } from "@/lib/i18n";
import { Section, SectionHeader } from "./ui/section";

const MODE_ICON: Record<PermissionModeId, LucideIcon> = {
  default: LockIcon,
  acceptEdits: Wrench,
  plan: ListTree,
  bypassPermissions: Zap,
};

type RowTone = "allow" | "ask" | "deny" | "auto";

interface DialogRow {
  labelKey: MessageKey;
  valueKey: MessageKey;
  tone: RowTone;
}

interface DialogView {
  chipKey: MessageKey;
  noteKey: MessageKey;
  title?: string;
  titleKey?: MessageKey;
  meta?: string;
  metaKey?: MessageKey;
  rows: DialogRow[];
}

const DIALOGS: Record<PermissionModeId, DialogView> = {
  default: {
    chipKey: "safety.dialogs.default.chip",
    noteKey: "safety.dialogs.default.note",
    title: "Bash",
    meta: "pnpm add drizzle-orm",
    rows: [
      {
        labelKey: "safety.dialogs.default.rows.allowOnce",
        valueKey: "safety.values.enter",
        tone: "allow",
      },
      {
        labelKey: "safety.dialogs.default.rows.allowAlways",
        valueKey: "safety.values.always",
        tone: "auto",
      },
      {
        labelKey: "safety.dialogs.default.rows.deny",
        valueKey: "safety.values.escape",
        tone: "deny",
      },
    ],
  },
  acceptEdits: {
    chipKey: "safety.dialogs.acceptEdits.chip",
    noteKey: "safety.dialogs.acceptEdits.note",
    title: "EditFile",
    meta: "src/db/schema.ts",
    rows: [
      {
        labelKey: "safety.dialogs.acceptEdits.rows.applied",
        valueKey: "safety.values.auto",
        tone: "auto",
      },
      {
        labelKey: "safety.dialogs.acceptEdits.rows.bashAsks",
        valueKey: "safety.values.ask",
        tone: "ask",
      },
      {
        labelKey: "safety.dialogs.acceptEdits.rows.denyWins",
        valueKey: "safety.values.deny",
        tone: "deny",
      },
    ],
  },
  plan: {
    chipKey: "safety.dialogs.plan.chip",
    noteKey: "safety.dialogs.plan.note",
    titleKey: "safety.dialogs.plan.title",
    metaKey: "safety.dialogs.plan.meta",
    rows: [
      {
        labelKey: "safety.dialogs.plan.rows.reads",
        valueKey: "safety.values.allow",
        tone: "allow",
      },
      {
        labelKey: "safety.dialogs.plan.rows.writes",
        valueKey: "safety.values.ask",
        tone: "ask",
      },
      {
        labelKey: "safety.dialogs.plan.rows.exit",
        valueKey: "safety.values.approve",
        tone: "auto",
      },
    ],
  },
  bypassPermissions: {
    chipKey: "safety.dialogs.bypassPermissions.chip",
    noteKey: "safety.dialogs.bypassPermissions.note",
    title: "Bash",
    meta: "pnpm test -- --coverage",
    rows: [
      {
        labelKey: "safety.dialogs.bypassPermissions.rows.noPrompts",
        valueKey: "safety.values.bypass",
        tone: "auto",
      },
      {
        labelKey: "safety.dialogs.bypassPermissions.rows.autonomy",
        valueKey: "safety.values.on",
        tone: "auto",
      },
      {
        labelKey: "safety.dialogs.bypassPermissions.rows.denyStill",
        valueKey: "safety.values.deny",
        tone: "deny",
      },
    ],
  },
};

const TONE: Record<RowTone, string> = {
  allow:
    "border-accent-500/25 bg-accent-500/10 text-accent-700 dark:text-accent-300",
  ask: "border-g-yellow/40 bg-g-yellow/10 text-[#b06000] dark:text-[#fdd663]",
  deny: "border-g-red/25 bg-g-red/10 text-g-red dark:text-[#f28b82]",
  auto: "border-brand-500/25 bg-brand-500/10 text-brand-700 dark:text-brand-300",
};

const SAFETY_FEATURES: Array<{
  id: "sandbox" | "rules" | "worktree";
  icon: LucideIcon;
}> = [
  { id: "sandbox", icon: ShieldCheck },
  { id: "rules", icon: ShieldAlert },
  { id: "worktree", icon: GitBranch },
];

export function Safety() {
  const { t } = useTranslation();
  return (
    <Section id="safety">
      <SectionHeader
        eyebrow={t("safety.eyebrow")}
        title={
          <>
            {t("safety.titleA")}{" "}
            <span className="text-brand-500">{t("safety.titleHighlight")}</span>{" "}
            {t("safety.titleB")}
          </>
        }
        description={t("safety.description")}
      />

      <div className="docs-container mt-14 grid grid-cols-1 gap-6 lg:grid-cols-[1fr_1.05fr]">
        {permissionModes.map((mode, index) => {
          const view = DIALOGS[mode.id];
          const ModeIcon = MODE_ICON[mode.id];
          return (
            <div key={mode.id} className="group contents">
              <label className="relative cursor-pointer overflow-hidden rounded-2xl border border-zinc-200 bg-white p-5 transition-all duration-300 hover:border-brand-500/30 has-checked:border-brand-500/40 has-checked:bg-brand-500/6 has-checked:shadow-glow has-focus-visible:ring-2 has-focus-visible:ring-brand-500 lg:col-start-1 dark:border-white/10 dark:bg-white/2 dark:has-checked:border-brand-500/40">
                <input
                  type="radio"
                  name="permission"
                  className="sr-only"
                  value={mode.id}
                  defaultChecked={index === 0}
                />
                <span className="flex items-start gap-4">
                  <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-brand-500/10 text-zinc-500 transition-colors group-has-checked:bg-brand-500 group-has-checked:text-white">
                    <ModeIcon aria-hidden="true" className="size-5" />
                  </span>
                  <span className="min-w-0">
                    <span className="flex items-center gap-2">
                      <span className="font-mono text-sm font-semibold text-foreground">
                        {mode.name}
                      </span>

                      <span className="hidden rounded-full bg-brand-500/15 px-2 py-0.5 text-[10px] font-semibold tracking-wide text-brand-600 uppercase group-has-checked:block dark:text-brand-300">
                        {t("common.selected")}
                      </span>
                    </span>
                    <span className="mt-1 block text-sm leading-relaxed text-muted-foreground">
                      {t(`safety.modes.${mode.id}.description`)}
                    </span>
                    <span className="mt-1 block text-xs text-zinc-400 dark:text-zinc-600">
                      {t(`safety.modes.${mode.id}.detail`)}
                    </span>
                  </span>
                </span>
              </label>
              <div className="order-last hidden group-has-checked:block lg:col-start-2 lg:row-start-1 lg:row-end-5">
                <Card className="sticky top-24 overflow-hidden p-1">
                  <div className="rounded-[0.9rem] bg-brand-50 p-1.5 dark:bg-black/40">
                    <div className="flex items-center gap-2 px-3 py-2">
                      <span className="size-2.5 rounded-full bg-g-blue" />
                      <span className="size-2.5 rounded-full bg-g-red" />
                      <span className="size-2.5 rounded-full bg-g-yellow" />
                      <span className="ml-2 font-mono text-[11px] text-zinc-400 dark:text-zinc-500">
                        {t("safety.dialogChrome")}
                      </span>
                    </div>

                    <div
                      data-dialog-panel
                      className="rounded-xl bg-card p-5 motion-safe:animate-reveal"
                    >
                      <div className="flex items-center justify-between gap-3">
                        <span className="inline-flex items-center gap-2 rounded-full border border-brand-950/10 bg-brand-50/70 px-2.5 py-1 text-[11px] font-medium text-zinc-600 dark:border-white/10 dark:bg-white/4 dark:text-zinc-300">
                          <span className="size-1.5 rounded-full bg-brand-500 dark:bg-brand-400" />
                          {t(view.chipKey)}
                        </span>
                        <span className="font-mono text-[11px] text-zinc-400 dark:text-zinc-500">
                          {view.titleKey ? t(view.titleKey) : view.title}
                        </span>
                      </div>

                      <div className="mt-5 rounded-lg border border-brand-950/10 bg-brand-50/70 px-3.5 py-3 font-mono text-[12.5px] text-zinc-700 dark:border-white/10 dark:bg-black/40 dark:text-zinc-200">
                        <span className="text-brand-600 dark:text-brand-400">
                          ${" "}
                        </span>
                        {view.metaKey ? t(view.metaKey) : view.meta}
                      </div>

                      <ul className="mt-4 space-y-2">
                        {view.rows.map((row) => (
                          <li
                            key={row.labelKey}
                            data-dialog-row
                            className="flex items-center justify-between gap-3 rounded-lg border border-brand-950/10 bg-brand-50/50 px-3 py-2 dark:border-white/6 dark:bg-white/2"
                          >
                            <span className="text-[13px] text-zinc-600 dark:text-zinc-300">
                              {t(row.labelKey)}
                            </span>
                            <span
                              className={cn(
                                "rounded-md border px-2 py-0.5 font-mono text-[11px]",
                                TONE[row.tone],
                              )}
                            >
                              {t(row.valueKey)}
                            </span>
                          </li>
                        ))}
                      </ul>
                    </div>
                  </div>
                  <p className="px-4 py-3 text-center text-xs text-muted-foreground">
                    {t(view.noteKey)}
                  </p>
                </Card>
              </div>
            </div>
          );
        })}
      </div>

      <div className="docs-container mt-6 grid grid-cols-1 gap-4 sm:grid-cols-3">
        {SAFETY_FEATURES.map((feature, index) => (
          <Reveal key={feature.id} delay={index * 0.06}>
            <div className="h-full rounded-2xl border border-border p-5 dark:bg-white/2">
              <feature.icon
                aria-hidden="true"
                className="size-5 text-brand-500 dark:text-brand-400"
              />
              <h3 className="mt-4 text-sm font-semibold text-foreground">
                {t(`safety.features.${feature.id}.title`)}
              </h3>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                {t(`safety.features.${feature.id}.body`)}
              </p>
            </div>
          </Reveal>
        ))}
      </div>

      <Reveal delay={0.1} className="docs-container mt-4">
        <div className="flex flex-wrap items-center justify-center gap-x-8 gap-y-3 rounded-2xl border border-border bg-brand-50/60 px-6 py-5 text-sm dark:bg-white/2">
          <span className="inline-flex items-center gap-2 text-zinc-500 dark:text-zinc-400">
            <HardDrive aria-hidden="true" className="size-4 text-zinc-400" />
            {t("safety.localNoteA")}
            <code className="font-mono text-xs text-zinc-700 dark:text-zinc-300">
              .yukino/
            </code>
          </span>
          <span className="inline-flex items-center gap-2 text-zinc-500 dark:text-zinc-400">
            <ShieldCheck
              aria-hidden="true"
              className="size-4 text-accent-600"
            />
            {t("safety.localNoteB")}
          </span>
        </div>
      </Reveal>
    </Section>
  );
}
