import { RuntimeStatus } from "@renderer/components/chat/runtime-status";
import { Button } from "@renderer/components/ui/button";
import { statusLabel } from "@shared/i18n";
import type { RuntimeAction, RuntimeSnapshot } from "@shared/workspace-types";
import { BotIcon, SquareIcon, TerminalIcon, UsersIcon } from "lucide-react";
import { useTranslation } from "react-i18next";

export function RuntimeAgents({
  data,
  busy,
  onAction,
}: {
  data: RuntimeSnapshot;
  busy: boolean;
  onAction: (action: RuntimeAction) => void;
}): React.JSX.Element {
  const { t, i18n } = useTranslation();

  return (
    <div className="flex flex-col gap-5.5">
      <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
        <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
          <BotIcon />
          {t("agents.subagents")}
          <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
            {data.subagents.length}
          </span>
        </h3>
        {data.subagents.length ? (
          data.subagents.map((agent) => (
            <div
              className="flex items-center gap-2.5 rounded-[10px] border border-border p-3 [&_p]:mt-1.25 [&_p]:text-[9px] [&_p]:leading-[1.6] [&_p]:text-muted-foreground [&_strong]:text-[11px] [&_strong]:font-[550]"
              key={agent.id}
            >
              <div className="grid size-8 shrink-0 place-items-center rounded-[9px] bg-secondary text-accent-foreground [&_svg]:size-4.25">
                <BotIcon />
              </div>
              <div className="min-w-0 flex-1 wrap-anywhere">
                <strong>{agent.role}</strong>
                <p>
                  {agent.background
                    ? t("agents.background")
                    : t("agents.foreground")}{" "}
                  · {t("counts.turns", { count: agent.turns })} ·{" "}
                  {t("counts.toolCalls", { count: agent.tools })}
                  {agent.activity ? ` · ${agent.activity}` : ""}
                </p>
              </div>
              <RuntimeStatus status={agent.status} />
            </div>
          ))
        ) : (
          <p className="py-2 text-[11px] text-muted-foreground">
            {t("agents.empty")}
          </p>
        )}
      </section>
      <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
        <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
          <UsersIcon />
          {t("agents.team")}
          <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
            {data.teammates.length}
          </span>
        </h3>
        {data.teammates.length ? (
          data.teammates.map((member) => (
            <div
              className="flex items-center gap-2.5 rounded-[10px] border border-border p-3 [&_p]:mt-1.25 [&_p]:text-[9px] [&_p]:leading-[1.6] [&_p]:text-muted-foreground [&_strong]:text-[11px] [&_strong]:font-[550] [&_strong_small]:ml-1.75 [&_strong_small]:text-[9px] [&_strong_small]:font-normal [&_strong_small]:text-muted-foreground"
              key={`${member.teamName}/${member.name}`}
            >
              <div className="grid size-8 shrink-0 place-items-center rounded-[9px] bg-secondary text-accent-foreground [&_svg]:size-4.25">
                <UsersIcon />
              </div>
              <div className="min-w-0 flex-1 wrap-anywhere">
                <strong>
                  {member.name}
                  <small>{member.teamName}</small>
                </strong>
                <p>
                  {t("counts.turns", { count: member.progress.turnCount })} ·{" "}
                  {t("counts.toolCalls", {
                    count: member.progress.toolUseCount,
                  })}{" "}
                  · {t("counts.tokens", { count: member.progress.tokenCount })}
                </p>
                {member.progress.lastActivity ? (
                  <p className="truncate">
                    {member.progress.lastActivity.activityDescription}
                  </p>
                ) : null}
                {member.lastMessage ? (
                  <details>
                    <summary className="text-xs text-accent-foreground">
                      {t("agents.latest")}
                    </summary>
                    <pre className="mt-2.5 max-h-65 overflow-auto rounded-[7px] border border-border bg-background p-3 font-mono text-[10px] leading-[1.7] wrap-anywhere whitespace-pre-wrap">
                      {member.lastMessage}
                    </pre>
                  </details>
                ) : null}
              </div>
              <RuntimeStatus status={member.status} />
              {["running", "idle"].includes(member.status) ? (
                <Button
                  size="icon-sm"
                  variant="ghost"
                  aria-label={t("agents.stop", { name: member.name })}
                  disabled={busy}
                  onClick={() => {
                    onAction({
                      type: "stop_teammate",
                      team: member.teamName,
                      name: member.name,
                    });
                  }}
                >
                  <SquareIcon />
                </Button>
              ) : null}
            </div>
          ))
        ) : (
          <p className="py-2 text-[11px] text-muted-foreground">
            {t("agents.noMembers")}
          </p>
        )}
      </section>
      <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
        <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
          <TerminalIcon />
          {t("agents.tasks")}
          <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
            {data.backgroundTasks.length}
          </span>
        </h3>
        {data.backgroundTasks.length ? (
          data.backgroundTasks.map((task) => (
            <div
              className="flex flex-col gap-2.25 rounded-[10px] border border-border p-3.5 text-[11px] [&_summary]:cursor-pointer [&_summary]:text-[10px] [&_summary]:text-accent-foreground"
              key={task.id}
            >
              <div className="flex items-center gap-2">
                <span className="min-w-0 flex-1 truncate font-medium">
                  {task.name}
                </span>
                <RuntimeStatus status={task.status} />
                {task.status === "running" ? (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={t("agents.stop", { name: task.name })}
                    disabled={busy}
                    onClick={() => {
                      onAction({ type: "stop_task", id: task.id });
                    }}
                  >
                    <SquareIcon />
                  </Button>
                ) : null}
              </div>
              <p className="text-xs text-muted-foreground">
                {statusLabel(t, task.kind)} ·{" "}
                {new Date(task.startedAt).toLocaleTimeString(i18n.language)}
              </p>
              <details>
                <summary>{t("agents.output")}</summary>
                <pre className="mt-2.5 max-h-65 overflow-auto rounded-[7px] border border-border bg-background p-3 font-mono text-[10px] leading-[1.7] wrap-anywhere whitespace-pre-wrap">
                  {task.output || t("agents.noOutput")}
                </pre>
              </details>
            </div>
          ))
        ) : (
          <p className="py-2 text-[11px] text-muted-foreground">
            {t("agents.noTasks")}
          </p>
        )}
      </section>
    </div>
  );
}
