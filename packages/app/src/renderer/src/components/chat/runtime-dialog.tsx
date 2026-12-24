import { AgentConsole } from "@renderer/components/chat/agent-console";
import { RuntimeAgents } from "@renderer/components/chat/runtime-agents";
import { RuntimeCapabilities } from "@renderer/components/chat/runtime-capabilities";
import { RuntimeTasks } from "@renderer/components/chat/runtime-tasks";
import { RuntimeWorkflows } from "@renderer/components/chat/runtime-workflows";
import { WorkbenchOverview } from "@renderer/components/chat/workbench-overview";
import { Button } from "@renderer/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@renderer/components/ui/dialog";
import { ChoiceSelect } from "@renderer/components/ui/select";
import { Spinner } from "@renderer/components/ui/spinner";
import {
  Tabs,
  TabsList,
  TabsTrigger,
  TabsContent,
} from "@renderer/components/ui/tabs";
import { workbenchPages } from "@renderer/lib/workbench-pages";
import type {
  RuntimeAction,
  RuntimeSnapshot,
  WorkbenchPage,
} from "@shared/workspace-types";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { BoxesIcon, HistoryIcon, RefreshCwIcon, XIcon } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

export function RuntimeDialog({
  open,
  onOpenChange,
  page,
  onPageChange,
  streaming,
  dirty,
  data,
  error,
  refreshing,
  onRefresh,
  onPrompt,
}: {
  open: boolean;
  onOpenChange: (value: boolean) => void;
  page: WorkbenchPage;
  onPageChange: (value: WorkbenchPage) => void;
  streaming: boolean;
  dirty: boolean;
  data: RuntimeSnapshot | undefined;
  error: Error | null;
  refreshing: boolean;
  onRefresh: () => void;
  onPrompt: (value: string) => void;
}): React.JSX.Element {
  const { t, i18n } = useTranslation();

  const client = useQueryClient();
  const [confirm, setConfirm] = useState<string | null>(null);
  const [mode, setMode] = useState<
    "code_only" | "conversation_only" | "code_and_conversation"
  >("code_only");
  const action = useMutation({
    mutationFn: (value: RuntimeAction) =>
      window.electronApi.runtimeAction(value),
    onSuccess: () => client.invalidateQueries({ queryKey: ["runtime"] }),
    onError: (cause) => toast.error(cause.message),
  });
  const rewind = useMutation({
    mutationFn: (id: string) => window.electronApi.rewind(id, mode),
    onSuccess: () => {
      setConfirm(null);
      onRefresh();
      toast.success(t("checkpoints.restored"));
    },
    onError: (cause) => toast.error(cause.message),
  });
  const prompt = (value: string): void => {
    onOpenChange(false);
    onPrompt(value);
  };
  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        className="flex h-[min(720px,calc(100dvh-48px))] flex-col gap-0 overflow-hidden p-0 sm:max-w-240"
        showCloseButton={false}
      >
        <div className="flex min-h-14 shrink-0 items-center gap-3 border-b border-border/70 px-5 max-[700px]:px-4">
          <span
            className="grid size-8 shrink-0 place-items-center rounded-lg bg-accent text-accent-foreground"
            aria-hidden="true"
          >
            <BoxesIcon className="size-4" />
          </span>
          <DialogTitle className="min-w-0 truncate pr-0">
            {t("actions.openWorkbench")}
          </DialogTitle>
          <div className="ml-auto flex shrink-0 items-center gap-1">
            <Button
              variant="ghost"
              size="icon-sm"
              aria-label={t("workbench.refresh")}
              onClick={onRefresh}
            >
              <RefreshCwIcon className={refreshing ? "animate-spin" : ""} />
            </Button>
            <DialogClose
              aria-label={t("common.close")}
              render={<Button variant="ghost" size="icon-sm" />}
            >
              <XIcon />
            </DialogClose>
          </div>
        </div>
        <DialogDescription className="sr-only">
          {t("workbench.description")}
        </DialogDescription>
        <Tabs
          value={page}
          onValueChange={(value) => {
            onPageChange(value as WorkbenchPage);
          }}
          orientation="vertical"
          className="flex min-h-0 min-w-0 flex-1 flex-row gap-0"
        >
          <div className="flex w-48 shrink-0 flex-col overflow-y-auto border-r border-border/70 bg-surface px-2.5 py-3 max-[700px]:w-14 max-[700px]:px-2">
            <TabsList
              aria-label={t("workbench.navigation")}
              className="flex h-auto w-full flex-col items-stretch gap-1 bg-transparent p-0"
            >
              {workbenchPages.map((item) => {
                const label = t(`workbench.${item.id}`);
                return (
                  <TabsTrigger
                    key={item.id}
                    value={item.id}
                    aria-label={label}
                    title={label}
                    className="h-9 min-w-0 flex-none justify-start gap-2.5 rounded-lg px-3 text-left text-[13px] text-muted-foreground after:hidden hover:bg-card max-[700px]:justify-center! max-[700px]:px-0 data-active:bg-accent data-active:text-accent-foreground data-active:shadow-none! dark:data-active:border-transparent dark:data-active:bg-accent dark:data-active:text-accent-foreground"
                  >
                    <item.icon />
                    <span className="truncate max-[700px]:hidden">{label}</span>
                  </TabsTrigger>
                );
              })}
            </TabsList>
          </div>
          <TabsContent
            key={page}
            value={page}
            className="@container/workbench min-h-0 min-w-0 flex-1 overflow-y-auto overscroll-contain p-6 wrap-anywhere max-[700px]:p-4"
          >
            <h2 className="mb-5 text-xl font-semibold tracking-tight">
              {t(`workbench.${page}`)}
            </h2>
            {error ? (
              <div
                role="alert"
                className="mb-4 flex flex-wrap items-center gap-2.5 rounded-lg bg-destructive/8 p-3 text-xs text-destructive [&>p]:min-w-0 [&>p]:flex-1"
              >
                <p>{error.message}</p>
                <Button size="sm" variant="outline" onClick={onRefresh}>
                  {t("common.retry")}
                </Button>
              </div>
            ) : null}
            {!data ? (
              !error ? (
                <div className="flex h-full flex-col items-center justify-center gap-3 p-5 text-center text-xs">
                  <Spinner />
                </div>
              ) : null
            ) : (
              <>
                {page === "overview" ? (
                  <WorkbenchOverview data={data} openPage={onPageChange} />
                ) : null}
                {page === "session" || page === "controls" || page === "mcp" ? (
                  <AgentConsole
                    page={page}
                    streaming={streaming}
                    dirty={dirty}
                  />
                ) : null}
                {page === "tasks" ? (
                  <RuntimeTasks
                    data={data}
                    streaming={streaming}
                    busy={action.isPending}
                    onAction={action.mutate}
                    onPrompt={prompt}
                  />
                ) : null}
                {page === "agents" ? (
                  <RuntimeAgents
                    data={data}
                    busy={action.isPending}
                    onAction={action.mutate}
                  />
                ) : null}
                {page === "workflows" ? (
                  <RuntimeWorkflows data={data} disabled={streaming} />
                ) : null}
                {page === "capabilities" || page === "context" ? (
                  <RuntimeCapabilities
                    data={data}
                    page={page}
                    disabled={streaming}
                    busy={action.isPending}
                    onAction={action.mutate}
                    onPrompt={prompt}
                  />
                ) : null}
                {page === "history" ? (
                  <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
                    <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
                      <HistoryIcon />
                      {t("workbench.history")}
                      <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
                        {data.checkpoints.length}
                      </span>
                    </h3>
                    {dirty ? (
                      <p className="mb-3 text-xs text-warning">
                        {t("checkpoints.saveDrafts")}
                      </p>
                    ) : null}
                    {data.checkpoints.length ? (
                      [...data.checkpoints].reverse().map((checkpoint) => (
                        <div
                          className="flex flex-wrap items-center gap-2.5 border-b border-border py-3 text-xs"
                          key={checkpoint.id}
                        >
                          <HistoryIcon className="size-4 shrink-0 text-muted-foreground" />
                          <div className="min-w-0 flex-1">
                            <p className="truncate font-medium">
                              {checkpoint.text || t("checkpoints.session")}
                            </p>
                            <span className="text-xs text-muted-foreground">
                              {new Date(checkpoint.timestamp).toLocaleString(
                                i18n.language,
                              )}{" "}
                              · {t("counts.files", { count: checkpoint.files })}
                            </span>
                          </div>
                          <Button
                            size="sm"
                            variant="outline"
                            disabled={streaming || dirty || rewind.isPending}
                            onClick={() => {
                              setConfirm(checkpoint.id);
                            }}
                          >
                            {t("checkpoints.restore")}
                          </Button>
                        </div>
                      ))
                    ) : (
                      <div className="flex flex-col items-center justify-center gap-3 rounded-[10px] border border-dashed border-border p-9 text-[11px] text-muted-foreground [&>svg]:size-6.75 [&>svg]:opacity-45">
                        <HistoryIcon />
                        <span>{t("checkpoints.empty")}</span>
                      </div>
                    )}
                    {confirm ? (
                      <div className="flex flex-col gap-3 rounded-[9px] border border-[color-mix(in_srgb,var(--warning)_35%,var(--border))] bg-[color-mix(in_srgb,var(--warning)_5%,var(--card))] p-3.75">
                        <strong className="text-[11px] font-medium text-warning">
                          {t("checkpoints.warning")}
                        </strong>
                        <ChoiceSelect
                          label={t("checkpoints.scope")}
                          className="w-full"
                          value={mode}
                          disabled={rewind.isPending}
                          onValueChange={setMode}
                          options={[
                            {
                              value: "code_only",
                              label: t("checkpoints.files"),
                            },
                            {
                              value: "conversation_only",
                              label: t("checkpoints.conversation"),
                            },
                            {
                              value: "code_and_conversation",
                              label: t("checkpoints.both"),
                            },
                          ]}
                        />
                        <div className="flex justify-end gap-2">
                          <Button
                            size="sm"
                            variant="ghost"
                            disabled={rewind.isPending}
                            onClick={() => {
                              setConfirm(null);
                            }}
                          >
                            {t("common.cancel")}
                          </Button>
                          <Button
                            size="sm"
                            variant="destructive"
                            disabled={streaming || dirty || rewind.isPending}
                            onClick={() => {
                              rewind.mutate(confirm);
                            }}
                          >
                            {rewind.isPending ? <Spinner /> : null}
                            {t("checkpoints.confirm")}
                          </Button>
                        </div>
                      </div>
                    ) : null}
                  </section>
                ) : null}
              </>
            )}
          </TabsContent>
        </Tabs>
      </DialogContent>
    </Dialog>
  );
}
