import { RuntimeStatus } from "@renderer/components/chat/runtime-status";
import { Button } from "@renderer/components/ui/button";
import { Input } from "@renderer/components/ui/input";
import type { RuntimeAction, RuntimeSnapshot } from "@shared/workspace-types";
import { cn } from "cn";
import {
  CheckIcon,
  ListChecksIcon,
  PauseIcon,
  PlayIcon,
  TargetIcon,
  Trash2Icon,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";

export function RuntimeTasks({
  data,
  streaming,
  busy,
  onAction,
  onPrompt,
}: {
  data: RuntimeSnapshot;
  streaming: boolean;
  busy: boolean;
  onAction: (action: RuntimeAction) => void;
  onPrompt: (value: string) => void;
}): React.JSX.Element {
  const { t, i18n } = useTranslation();

  const [objective, setObjective] = useState("");
  const [budget, setBudget] = useState("");
  const goal = data.goal;
  const completed = data.tasks.filter(
    (task) => task.status === "completed",
  ).length;
  return (
    <div className="flex flex-col gap-5.5">
      <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
        <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
          <TargetIcon />
          {t("tasks.persistent")}
          {goal ? (
            <RuntimeStatus className="ml-auto" status={goal.status} />
          ) : null}
        </h3>
        {goal ? (
          <>
            <p className="text-sm leading-[1.8] font-medium wrap-anywhere">
              {goal.objective}
            </p>
            <div className="flex flex-wrap items-center gap-x-7 gap-y-3 py-2 [&>span]:flex [&>span]:flex-col [&>span]:gap-1 [&>span]:text-[10px] [&>span]:text-muted-foreground [&>span>strong]:text-xl [&>span>strong]:font-medium [&>span>strong]:tracking-tight [&>span>strong]:text-foreground [&>span>strong]:tabular-nums">
              <span>
                <strong>{goal.turnsExecuted}</strong>
                {t("tasks.turns")}
              </span>
              <span>
                <strong>{Math.round(goal.activeMs / 60000)}</strong>
                {t("tasks.minutes")}
              </span>
              <span>
                <strong>{goal.tokensUsed.toLocaleString(i18n.language)}</strong>
                {goal.tokenBudget === null
                  ? t("tasks.tokens")
                  : t("tasks.budget", {
                      budget: goal.tokenBudget.toLocaleString(i18n.language),
                    })}
              </span>
            </div>
            {goal.tokenBudget !== null ? (
              <progress
                className="h-1 w-full appearance-none overflow-hidden rounded-[3px] border-0 bg-muted [&::-moz-progress-bar]:rounded-[3px] [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:rounded-[3px] [&::-webkit-progress-bar]:bg-muted [&::-webkit-progress-value]:rounded-[3px] [&::-webkit-progress-value]:bg-primary [&::-webkit-progress-value]:transition-[width] [&::-webkit-progress-value]:duration-250"
                aria-label={t("tasks.usage")}
                max={goal.tokenBudget}
                value={Math.min(goal.tokensUsed, goal.tokenBudget)}
              />
            ) : null}
            {goal.lastBlockReason ? (
              <p className="text-xs text-warning">{goal.lastBlockReason}</p>
            ) : null}
            <div className="flex gap-2">
              {goal.status === "active" ? (
                <Button
                  size="sm"
                  variant="outline"
                  disabled={busy}
                  onClick={() => {
                    onAction({ type: "pause_goal" });
                  }}
                >
                  <PauseIcon />
                  {t("tasks.pause")}
                </Button>
              ) : ["paused", "blocked", "max_turns"].includes(goal.status) ? (
                <Button
                  size="sm"
                  disabled={streaming || busy}
                  onClick={() => {
                    onPrompt(
                      goal.status === "max_turns"
                        ? "/goal continue"
                        : "/goal resume",
                    );
                  }}
                >
                  <PlayIcon />
                  {t("tasks.resume")}
                </Button>
              ) : null}
              <Button
                variant="ghost"
                size="icon-sm"
                aria-label={t("tasks.clear")}
                disabled={streaming || busy}
                onClick={() => {
                  onAction({ type: "clear_goal" });
                }}
              >
                <Trash2Icon />
              </Button>
            </div>
          </>
        ) : (
          <form
            className="flex flex-col gap-2.5"
            onSubmit={(event) => {
              event.preventDefault();
              if (objective.trim()) {
                onPrompt(
                  `/goal ${budget ? `--budget ${budget} ` : ""}${objective.trim()}`,
                );
              }
            }}
          >
            <Input
              className="text-[11px] md:text-[11px]"
              aria-label={t("tasks.goal")}
              placeholder={t("tasks.placeholder")}
              value={objective}
              onChange={(event) => {
                setObjective(event.target.value);
              }}
              maxLength={4000}
              disabled={streaming}
              required
            />
            <div className="flex flex-wrap gap-2">
              <Input
                className="max-w-48 min-w-0 flex-1 text-[11px] md:text-[11px]"
                aria-label={t("tasks.tokenBudget")}
                placeholder={t("tasks.budgetPlaceholder")}
                type="number"
                min={1}
                max={Number.MAX_SAFE_INTEGER}
                step={1}
                value={budget}
                onChange={(event) => {
                  setBudget(event.target.value);
                }}
                disabled={streaming}
              />
              <Button
                size="sm"
                type="submit"
                disabled={streaming || !objective.trim()}
              >
                <PlayIcon />
                {t("tasks.start")}
              </Button>
            </div>
          </form>
        )}
      </section>
      <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
        <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
          <ListChecksIcon />
          {t("common.tasks")}
          <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
            {completed} / {data.tasks.length}
          </span>
        </h3>
        {data.tasks.length ? (
          <>
            <progress
              className="h-1 w-full appearance-none overflow-hidden rounded-[3px] border-0 bg-muted [&::-moz-progress-bar]:rounded-[3px] [&::-moz-progress-bar]:bg-primary [&::-webkit-progress-bar]:rounded-[3px] [&::-webkit-progress-bar]:bg-muted [&::-webkit-progress-value]:rounded-[3px] [&::-webkit-progress-value]:bg-primary [&::-webkit-progress-value]:transition-[width] [&::-webkit-progress-value]:duration-250"
              aria-label={t("tasks.completion")}
              max={data.tasks.length}
              value={completed}
            />
            {data.tasks.map((task) => (
              <details className="border-b border-border" key={task.id}>
                <summary className="flex cursor-pointer list-none items-center gap-2.25 py-2.5 text-[11px]">
                  <span
                    className={cn(
                      "grid size-[19px] shrink-0 place-items-center rounded-[6px] border border-input text-[8px] text-muted-foreground [&>svg]:size-[11px]",
                      task.status === "completed" &&
                        "border-[color-mix(in_srgb,var(--success)_35%,var(--border))] bg-[color-mix(in_srgb,var(--success)_7%,transparent)] text-success",
                    )}
                  >
                    {task.status === "completed" ? <CheckIcon /> : task.id}
                  </span>
                  <span className="min-w-0 flex-1 wrap-anywhere">
                    {task.subject}
                  </span>
                  <RuntimeStatus status={task.status} />
                </summary>
                <div className="px-0 pb-3.25 pl-7 text-[11px] leading-[1.8] wrap-anywhere whitespace-pre-wrap text-muted-foreground [&_p]:mt-1.75">
                  {task.description || task.subject}
                  {task.owner ? (
                    <p>
                      {t("tasks.owner")} {task.owner}
                    </p>
                  ) : null}
                  {task.blockedBy.length ? (
                    <p>
                      {t("tasks.blockedBy")} {task.blockedBy.join(", ")}
                    </p>
                  ) : null}
                  {task.priority ? (
                    <p>
                      {t("tasks.priority")}{" "}
                      {
                        {
                          high: t("tasks.high"),
                          medium: t("tasks.medium"),
                          low: t("tasks.low"),
                        }[task.priority]
                      }
                    </p>
                  ) : null}
                </div>
              </details>
            ))}
          </>
        ) : (
          <div className="flex flex-col items-center justify-center gap-3 rounded-[10px] border border-dashed border-border p-9 text-[11px] text-muted-foreground [&>svg]:size-6.75 [&>svg]:opacity-45">
            <ListChecksIcon />
            <span>{t("tasks.empty")}</span>
          </div>
        )}
      </section>
    </div>
  );
}
