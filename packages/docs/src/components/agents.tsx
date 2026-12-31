import { Card } from "@/components/ui/card";
import {
  ArrowRight,
  Check,
  GitBranch,
  Inbox,
  LoaderCircle,
  NetworkIcon,
  Users,
  WorkflowIcon,
  type LucideIcon,
} from "lucide-react";
import { Reveal } from "./ui/reveal";
import { cn } from "cn";
import { agentCards } from "@/lib/content";
import { useTranslation } from "react-i18next";
import type { MessageKey } from "@/lib/i18n";
import { Section, SectionHeader } from "./ui/section";

type TaskId = "lead" | "security" | "perf" | "docs";

const TEAM: Array<{
  id: TaskId;
  name: string;
  model: string;
  status: "lead" | "done" | "running";
}> = [
  { id: "lead", name: "lead", model: "claude-sonnet-4", status: "lead" },
  {
    id: "security",
    name: "security-auditor",
    model: "claude-sonnet-4",
    status: "done",
  },
  {
    id: "perf",
    name: "perf-auditor",
    model: "gpt-5-codex",
    status: "running",
  },
  {
    id: "docs",
    name: "docs-writer",
    model: "claude-haiku-4",
    status: "running",
  },
];

const MESSAGES: Array<{
  id: "m1" | "m2" | "m3";
  from: string;
  tone: "to" | "from";
}> = [
  { id: "m1", from: "lead", tone: "to" },
  { id: "m2", from: "security-auditor", tone: "from" },
  { id: "m3", from: "perf-auditor", tone: "from" },
];

const DELEGATE: Array<{
  icon: LucideIcon;
  name: string;
  detailKey: MessageKey;
}> = [
  {
    icon: GitBranch,
    name: "fork",
    detailKey: "agents.delegateFork",
  },
  {
    icon: Inbox,
    name: "background",
    detailKey: "agents.delegateBackground",
  },
  {
    icon: Users,
    name: "team",
    detailKey: "agents.delegateTeam",
  },
];

export function Agents() {
  const { t } = useTranslation();
  return (
    <Section id="agents" className="bg-brand-50/50 dark:bg-white/1.5">
      <SectionHeader
        eyebrow={t("agents.eyebrow")}
        title={
          <>
            {t("agents.titleA")}{" "}
            <span className="text-brand-500">{t("agents.titleHighlight")}</span>
          </>
        }
        description={t("agents.description")}
      />

      <div className="docs-container mt-14 grid grid-cols-1 gap-6 lg:grid-cols-[1.05fr_1fr]">
        <Reveal>
          <div className="flex h-full flex-col gap-4">
            {agentCards.map((agent, index) => (
              <div
                key={agent.id}
                className="group flex items-start gap-4 rounded-2xl border border-border p-5 transition-colors hover:border-brand-500/40 hover:bg-brand-500/4 dark:bg-white/2"
              >
                <span className="grid size-11 shrink-0 place-items-center rounded-xl bg-brand-500/12 text-brand-600 dark:bg-brand-400/12 dark:text-brand-300">
                  <agent.icon aria-hidden="true" className="size-5" />
                </span>
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="font-mono text-sm font-semibold text-foreground">
                      {agent.name}
                    </span>
                    <span className="rounded-full border border-brand-950/8 px-2 py-0.5 text-[10px] font-medium tracking-wide text-zinc-500 uppercase dark:border-white/8 dark:text-zinc-400">
                      {t(`agents.cards.${agent.id}.role`)}
                    </span>
                  </div>
                  <p className="mt-1.5 text-sm leading-relaxed text-muted-foreground">
                    {t(`agents.cards.${agent.id}.description`)}
                  </p>
                  <div className="mt-3 flex flex-wrap gap-2">
                    <span className="rounded-md bg-brand-500/10 px-2 py-0.5 font-mono text-[10px] text-zinc-500 dark:bg-white/6 dark:text-zinc-400">
                      {t(`agents.cards.${agent.id}.tool1`)}
                    </span>
                    <span className="rounded-md bg-brand-500/10 px-2 py-0.5 font-mono text-[10px] text-zinc-500 dark:bg-white/6 dark:text-zinc-400">
                      {t(`agents.cards.${agent.id}.tool2`)}
                    </span>
                  </div>
                </div>
                <span className="hidden self-center text-xs text-zinc-400 sm:block">
                  {String(index + 1).padStart(2, "0")}
                </span>
              </div>
            ))}

            <div className="rounded-2xl border border-border p-5 dark:bg-white/2">
              <div className="flex items-center gap-3">
                <WorkflowIcon
                  aria-hidden="true"
                  className="size-5 text-brand-500"
                />
                <h3 className="text-sm font-semibold text-foreground">
                  {t("agents.customTitle")}
                </h3>
              </div>
              <p className="mt-2 text-sm leading-relaxed text-muted-foreground">
                {t("agents.customBodyA")}{" "}
                <code className="font-mono text-xs text-zinc-700 dark:text-zinc-300">
                  ~/.yukino/agents/
                </code>
                {t("agents.customBodyB")}
              </p>
            </div>

            <div className="rounded-2xl border border-border p-5 dark:bg-white/2">
              <div className="flex items-center gap-3">
                <NetworkIcon
                  aria-hidden="true"
                  className="size-5 text-brand-500"
                />
                <h3 className="text-sm font-semibold text-foreground">
                  {t("agents.delegateTitle")}
                </h3>
              </div>
              <ul className="mt-3 space-y-2.5">
                {DELEGATE.map((mode) => (
                  <li key={mode.name} className="flex items-start gap-2.5">
                    <span className="mt-0.5 shrink-0">
                      <mode.icon
                        aria-hidden="true"
                        className="size-3.5 text-brand-500 dark:text-brand-400"
                      />
                    </span>
                    <span className="text-sm leading-relaxed text-muted-foreground">
                      <code className="font-mono text-xs font-semibold text-zinc-700 dark:text-zinc-300">
                        {mode.name}
                      </code>{" "}
                      — {t(mode.detailKey)}
                    </span>
                  </li>
                ))}
              </ul>
            </div>
          </div>
        </Reveal>

        <Reveal delay={0.12}>
          <Card>
            <div className="flex items-center justify-between gap-3 border-b border-border px-5 py-4">
              <div className="flex items-center gap-2.5">
                <span className="grid size-8 place-items-center rounded-lg bg-brand-500/12 text-brand-600 dark:bg-brand-400/12 dark:text-brand-300">
                  <Users aria-hidden="true" className="size-4" />
                </span>
                <div>
                  <p className="font-mono text-sm font-semibold text-foreground">
                    {t("agents.team.name", { name: "payments-audit" })}
                  </p>
                  <p className="text-[11px] text-zinc-400 dark:text-zinc-500">
                    {t("agents.team.members", { count: TEAM.length })}
                  </p>
                </div>
              </div>
              <span className="inline-flex items-center gap-1.5 rounded-full bg-accent-500/12 px-2.5 py-1 text-[11px] font-medium text-accent-600 dark:text-accent-400">
                <span className="size-1.5 rounded-full bg-accent-500" />
                {t("common.live")}
              </span>
            </div>

            <ul className="space-y-1 px-3 py-4">
              {TEAM.map((member, index) => (
                <li
                  key={member.name}
                  style={{ animationDelay: index * 0.08 + "s" }}
                  className="flex reveal-on-scroll items-center gap-3 rounded-xl px-2.5 py-2.5 transition-colors hover:bg-brand-50/70 dark:hover:bg-white/3"
                >
                  <span
                    className={cn(
                      "ml-1 size-1.5 shrink-0 rounded-full",
                      member.status === "lead" && "bg-brand-500",
                      member.status === "done" && "bg-accent-500",
                      member.status === "running" && "bg-g-yellow",
                    )}
                  />
                  <span className="w-32 shrink-0 truncate font-mono text-[12.5px] text-zinc-800 dark:text-zinc-200">
                    {member.name}
                  </span>
                  <span className="hidden flex-1 truncate text-[12px] text-zinc-400 sm:block dark:text-zinc-500">
                    {t(`agents.team.tasks.${member.id}`)}
                  </span>
                  <span className="ml-auto font-mono text-[10.5px] text-zinc-400 dark:text-zinc-600">
                    {member.model}
                  </span>
                  <span className="grid size-5 shrink-0 place-items-center">
                    {member.status === "running" ? (
                      <LoaderCircle
                        aria-hidden="true"
                        className="size-3.5 animate-spin-slow text-g-yellow"
                      />
                    ) : (
                      <Check
                        aria-hidden="true"
                        className="size-3.5 text-accent-500"
                      />
                    )}
                  </span>
                </li>
              ))}
            </ul>

            <div className="border-t border-border px-5 py-4">
              <div className="flex items-center gap-2 text-[11px] font-medium tracking-wide text-zinc-400 uppercase dark:text-zinc-500">
                <Inbox aria-hidden="true" className="size-3.5" />
                {t("agents.team.mailbox")}
              </div>
              <div className="mt-3 space-y-2">
                {MESSAGES.map((message, index) => (
                  <div
                    key={index}
                    style={{ animationDelay: index * 0.12 + "s" }}
                    className={cn(
                      "flex reveal-on-scroll items-start gap-2 rounded-lg border px-3 py-2 font-mono text-[11.5px]",
                      message.tone === "to"
                        ? "border-brand-500/20 bg-brand-500/6 text-brand-700 dark:text-brand-300"
                        : "border-border bg-brand-50/50 text-zinc-600 dark:bg-white/2 dark:text-zinc-400",
                    )}
                  >
                    <ArrowRight
                      aria-hidden="true"
                      className={cn(
                        "mt-0.5 size-3 shrink-0",
                        message.tone === "to"
                          ? "text-brand-500"
                          : "rotate-180 text-accent-500",
                      )}
                    />
                    <span className="font-semibold">{message.from}:</span>
                    <span className="min-w-0 flex-1">
                      {t(`agents.team.messages.${message.id}`)}
                    </span>
                  </div>
                ))}
              </div>
            </div>

            <div className="flex items-center justify-between gap-3 border-t border-border bg-brand-50/50 px-5 py-3 text-[11px] text-zinc-400 dark:bg-white/2 dark:text-zinc-500">
              <span className="inline-flex items-center gap-1.5">
                <GitBranch aria-hidden="true" className="size-3.5" />
                {t("agents.team.worktrees")}
              </span>
              <span className="inline-flex items-center gap-1.5">
                <Inbox aria-hidden="true" className="size-3.5" />
                {t("agents.team.mailboxes")}
              </span>
              <span className="font-mono">{t("agents.team.teamsKey")}</span>
            </div>
          </Card>
        </Reveal>
      </div>
    </Section>
  );
}
