import { RuntimeStatus } from "@renderer/components/chat/runtime-status";
import { Button } from "@renderer/components/ui/button";
import type { RuntimeSnapshot, WorkbenchPage } from "@shared/workspace-types";
import {
  ArrowUpRightIcon,
  BotIcon,
  BoxesIcon,
  ListChecksIcon,
  WorkflowIcon,
} from "lucide-react";
import { useTranslation } from "react-i18next";

export function WorkbenchOverview({
  data,
  openPage,
}: {
  data: RuntimeSnapshot;
  openPage: (page: WorkbenchPage) => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const completedTasks = data.tasks.filter(
    (task) => task.status === "completed",
  ).length;
  const activeAgents =
    data.subagents.filter((agent) => agent.status === "running").length +
    data.teammates.filter((agent) => agent.status === "running").length;
  const activeWorkflows = data.workflows.filter(
    (run) => run.status === "running",
  );
  const shortcuts = [
    {
      page: "tasks",
      title: t("workbench.completed"),
      value: `${completedTasks}/${data.tasks.length}`,
      icon: ListChecksIcon,
    },
    {
      page: "agents",
      title: t("workbench.active"),
      value: activeAgents,
      icon: BotIcon,
    },
    {
      page: "workflows",
      title: t("workbench.running"),
      value: activeWorkflows.length,
      icon: WorkflowIcon,
    },
    {
      page: "mcp",
      title: t("workbench.connected"),
      value: data.mcpServers.length,
      icon: BoxesIcon,
    },
  ] as const;
  const nextTask =
    data.tasks.find((task) => task.status === "in_progress") ??
    data.tasks.find((task) => task.status === "pending");
  return (
    <div className="space-y-6">
      <section className="flex min-w-0 flex-col gap-2.5">
        <h3 className="text-sm font-semibold">{t("workbench.current")}</h3>
        {data.goal || nextTask ? (
          <Button
            variant="ghost"
            className="h-auto min-h-11 justify-start gap-3 rounded-xl bg-surface px-3 py-2 text-[13px] whitespace-normal"
            onClick={() => {
              openPage("tasks");
            }}
          >
            <ListChecksIcon className="text-accent-foreground" />
            <span className="min-w-0 flex-1 text-left wrap-anywhere">
              {data.goal?.objective ?? nextTask?.subject}
            </span>
            <RuntimeStatus status={data.goal?.status ?? nextTask!.status} />
          </Button>
        ) : null}
        {activeWorkflows.map((run) => (
          <Button
            variant="ghost"
            key={run.runId}
            className="h-auto min-h-11 justify-start gap-3 rounded-xl bg-surface px-3 py-2 text-[13px] whitespace-normal"
            onClick={() => {
              openPage("workflows");
            }}
          >
            <WorkflowIcon className="text-accent-foreground" />
            <span className="min-w-0 flex-1 text-left wrap-anywhere">
              {run.workflowName}
            </span>
            <RuntimeStatus status={run.status} />
          </Button>
        ))}
        {!data.goal && !nextTask && !activeWorkflows.length ? (
          <p className="text-xs text-muted-foreground">{t("workbench.idle")}</p>
        ) : null}
      </section>
      <div className="grid grid-cols-2 gap-px overflow-hidden rounded-xl border border-border/70 bg-border/70 @min-[590px]/workbench:grid-cols-4">
        {shortcuts.map(({ page, title, value, icon: Icon }) => (
          <button
            key={page}
            type="button"
            className="group flex min-w-0 flex-col items-start gap-2 bg-surface p-3 text-left -outline-offset-2 transition-colors hover:bg-accent"
            onClick={() => {
              openPage(page);
            }}
          >
            <span className="flex w-full items-center justify-between gap-2">
              <Icon className="size-4 text-accent-foreground" />
              <ArrowUpRightIcon className="size-3.5 shrink-0 text-muted-foreground group-hover:text-accent-foreground" />
            </span>
            <span className="text-lg leading-none font-semibold tabular-nums">
              {value}
            </span>
            <span className="text-xs leading-tight text-muted-foreground">
              {title}
            </span>
          </button>
        ))}
      </div>
    </div>
  );
}
