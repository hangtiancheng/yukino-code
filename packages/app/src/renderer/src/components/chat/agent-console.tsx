import { Button } from "@renderer/components/ui/button";
import { Input } from "@renderer/components/ui/input";
import { ChoiceSelect } from "@renderer/components/ui/select";
import { Switch } from "@renderer/components/ui/switch";
import { Textarea } from "@renderer/components/ui/textarea";
import type { AgentControl, AgentState } from "@shared/agent-types";
import { statusLabel } from "@shared/i18n";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { MCPExposure, MCPServerConfig } from "@yukino.js/yukino";
import {
  DownloadIcon,
  GitBranchIcon,
  RefreshCwIcon,
  UploadIcon,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { toast } from "sonner";
import { z } from "zod";

function Section({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}): React.JSX.Element {
  return (
    <section className="space-y-3 rounded-xl border bg-background/60 p-4">
      <h3 className="text-sm font-semibold">{title}</h3>
      {children}
    </section>
  );
}

export function AgentConsole({
  page,
  streaming,
  dirty,
}: {
  page: "session" | "controls" | "mcp";
  streaming: boolean;
  dirty: boolean;
}): React.JSX.Element {
  const { t, i18n } = useTranslation();

  const client = useQueryClient();
  const state = useQuery({
    queryKey: ["agent-state"],
    queryFn: () => window.electronApi.getAgentState(),
    refetchInterval: 1500,
  });
  const [name, setName] = useState("");
  const [tags, setTags] = useState("");
  const [label, setLabel] = useState("");
  const [summary, setSummary] = useState(false);
  const [summaryFocus, setSummaryFocus] = useState("");
  const [compactionFocus, setCompactionFocus] = useState("");
  const [format, setFormat] = useState<"jsonl" | "html">("jsonl");
  const [scope, setScope] = useState<"active" | "tree">("tree");
  const [redact, setRedact] = useState(true);
  const [serverName, setServerName] = useState("");
  const [transport, setTransport] = useState<"stdio" | "http">("stdio");
  const [address, setAddress] = useState("");
  const [uri, setUri] = useState("");
  const [resourceServer, setResourceServer] = useState("");
  const [result, setResult] = useState<unknown>();
  const [resourcePage, setResourcePage] = useState<{
    server: string;
    templates?: boolean;
  } | null>(null);
  const [advanced, setAdvanced] = useState("");
  const mutation = useMutation({
    mutationFn: (action: AgentControl) =>
      window.electronApi.controlAgent(action),
    onSuccess: (value, action) => {
      if (action.type === "mcp_resources" || action.type === "mcp_read") {
        setResult(value);
        setResourcePage(
          action.type === "mcp_resources"
            ? { server: action.server, templates: action.templates }
            : null,
        );
      }
      void client.invalidateQueries({ queryKey: ["agent-state"] });
      void client.invalidateQueries({ queryKey: ["runtime"] });
    },
    onError: (error) => toast.error(error.message),
  });
  const transfer = useMutation({
    mutationFn: (action: "import" | "export" | "diagnostics") =>
      window.electronApi.transferSession(action, { format, scope, redact }),
    onSuccess: (saved) => {
      if (saved) {
        toast.success(t("session.transferred"));
      }
    },
    onError: (error) => toast.error(error.message),
  });
  const busy = mutation.isPending || transfer.isPending;
  const idleOnly = busy || streaming || Boolean(state.data?.busy);
  const act = (action: AgentControl): void => {
    mutation.mutate(action);
  };
  if (state.error) {
    return (
      <p role="alert" className="text-destructive">
        {state.error.message}
      </p>
    );
  }
  const data = state.data;
  if (!data) {
    return (
      <p className="text-xs text-muted-foreground">{t("session.loading")}</p>
    );
  }
  const queue = data.queue;
  const branchSummary = summary && (summaryFocus.trim() || true);
  return (
    <div className="space-y-5 text-xs">
      {page === "session" ? (
        <>
          <Section title={t("session.details")}>
            <p className="font-mono break-all text-muted-foreground">
              {data.sessionId}
            </p>
            <div className="flex gap-2">
              <Input
                aria-label={t("session.name")}
                placeholder={data.metadata.name || t("session.name")}
                value={name}
                onChange={(event) => {
                  setName(event.target.value);
                }}
              />
              <Button
                size="sm"
                disabled={idleOnly || !name.trim()}
                onClick={() => {
                  act({
                    type: "metadata",
                    metadata: { ...data.metadata, name: name.trim() },
                  });
                }}
              >
                {t("session.rename")}
              </Button>
            </div>
            <div className="flex gap-2">
              <Input
                aria-label={t("session.tags")}
                placeholder={
                  data.metadata.tags?.join(", ") || t("session.tagsPlaceholder")
                }
                value={tags}
                onChange={(event) => {
                  setTags(event.target.value);
                }}
              />
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly}
                onClick={() => {
                  act({
                    type: "metadata",
                    metadata: {
                      ...data.metadata,
                      tags: tags
                        .split(",")
                        .map((value) => value.trim())
                        .filter(Boolean),
                    },
                  });
                }}
              >
                {t("session.saveTags")}
              </Button>
            </div>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly || dirty}
                onClick={() => {
                  act({ type: "clone" });
                }}
              >
                <GitBranchIcon /> {t("session.clone")}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                disabled={idleOnly}
                onClick={() => {
                  act({
                    type: "metadata",
                    metadata: {
                      ...data.metadata,
                      archived: !data.metadata.archived,
                    },
                  });
                }}
              >
                {data.metadata.archived
                  ? t("session.unarchive")
                  : t("session.archive")}
              </Button>
            </div>
          </Section>
          <Section title={t("session.transfer")}>
            <div className="grid grid-cols-2 gap-2">
              <ChoiceSelect
                label={t("session.format")}
                value={format}
                onValueChange={setFormat}
                options={[
                  { value: "jsonl", label: t("session.jsonl") },
                  { value: "html", label: t("session.html") },
                ]}
              />
              <ChoiceSelect
                label={t("session.scope")}
                value={scope}
                onValueChange={setScope}
                options={[
                  { value: "tree", label: t("session.allBranches") },
                  { value: "active", label: t("session.activeBranch") },
                ]}
              />
            </div>
            <label className="flex items-center justify-between gap-2">
              {t("session.redact")}
              <Switch checked={redact} onCheckedChange={setRedact} />
            </label>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                disabled={idleOnly}
                onClick={() => {
                  transfer.mutate("export");
                }}
              >
                <DownloadIcon /> {t("session.export")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly || dirty}
                onClick={() => {
                  transfer.mutate("import");
                }}
              >
                <UploadIcon /> {t("session.import")}
              </Button>
              <Button
                size="sm"
                variant="ghost"
                disabled={idleOnly}
                onClick={() => {
                  transfer.mutate("diagnostics");
                }}
              >
                {t("session.diagnostics")}
              </Button>
            </div>
          </Section>
          <Section title={t("session.branches")}>
            {dirty ? (
              <p className="text-warning">{t("session.saveDrafts")}</p>
            ) : null}
            <label className="flex items-center justify-between gap-3">
              {t("session.summarize")}
              <Switch checked={summary} onCheckedChange={setSummary} />
            </label>
            {summary ? (
              <Input
                aria-label={t("session.focus")}
                placeholder={t("session.focusPlaceholder")}
                value={summaryFocus}
                onChange={(event) => {
                  setSummaryFocus(event.target.value);
                }}
              />
            ) : null}
            <Input
              aria-label={t("session.label")}
              placeholder={t("session.labelPlaceholder")}
              value={label}
              onChange={(event) => {
                setLabel(event.target.value);
              }}
            />
            <Button
              size="sm"
              variant="outline"
              disabled={idleOnly || dirty}
              onClick={() => {
                act({
                  type: "navigate",
                  entryId: null,
                  summary: branchSummary,
                });
              }}
            >
              {t("session.start")}
            </Button>
            <div className="space-y-2">
              {data.entries.map((entry) => (
                <div
                  key={entry.id}
                  className={`rounded-lg border p-3 ${entry.active ? "border-primary/30 bg-accent/30" : "bg-muted/40"}`}
                >
                  <p className="mb-1 flex items-center gap-2 font-medium">
                    <GitBranchIcon className="size-3" />
                    {statusLabel(t, entry.role)}
                    {entry.active ? (
                      <span className="text-primary">
                        {t("session.activeBranch")}
                      </span>
                    ) : null}
                    {entry.label ? (
                      <span className="rounded bg-secondary px-1.5 py-0.5">
                        {entry.label}
                      </span>
                    ) : null}
                  </p>
                  <p className="mb-2 line-clamp-3 whitespace-pre-wrap text-muted-foreground">
                    {entry.text}
                  </p>
                  <p
                    className="mb-2 truncate font-mono text-[10px] text-muted-foreground"
                    title={entry.parentId ?? t("session.root")}
                  >
                    {entry.id} ← {entry.parentId ?? t("session.root")}
                  </p>
                  <div className="flex flex-wrap gap-2">
                    <Button
                      size="xs"
                      variant="outline"
                      disabled={idleOnly || dirty}
                      onClick={() => {
                        act({
                          type: "navigate",
                          entryId: entry.id,
                          summary: branchSummary,
                        });
                      }}
                    >
                      {t("session.navigate")}
                    </Button>
                    {entry.role === "user" ? (
                      <Button
                        size="xs"
                        variant="outline"
                        disabled={idleOnly || dirty}
                        onClick={() => {
                          act({ type: "fork", entryId: entry.id });
                        }}
                      >
                        {t("session.fork")}
                      </Button>
                    ) : null}
                    <Button
                      size="xs"
                      variant="ghost"
                      disabled={idleOnly}
                      onClick={() => {
                        act({
                          type: "label",
                          entryId: entry.id,
                          label: label.trim() || null,
                        });
                      }}
                    >
                      {label.trim()
                        ? t("session.setLabel")
                        : t("session.clearLabel")}
                    </Button>
                  </div>
                </div>
              ))}
            </div>
          </Section>
        </>
      ) : null}
      {page === "controls" ? (
        <>
          <Section title={t("controls.title")}>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                disabled={idleOnly}
                onClick={() => {
                  act({ type: "reload" });
                }}
              >
                <RefreshCwIcon /> {t("controls.reload")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly}
                onClick={() => {
                  act({
                    type: "compact",
                    instructions: compactionFocus.trim() || undefined,
                  });
                }}
              >
                {t("common.compact")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={busy || !data.retry}
                onClick={() => {
                  act({ type: "abort_retry" });
                }}
              >
                {t("controls.abortRetry")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={busy || !data.codeMode.activeToolCallIds.length}
                onClick={() => {
                  act({ type: "stop_code" });
                }}
              >
                {t("controls.stopCode")}
              </Button>
            </div>
            <p className="text-muted-foreground">
              {data.retry
                ? t("controls.retryPending", { reason: data.retry.reason })
                : t("controls.noRetry")}{" "}
              ·{" "}
              {t("counts.codeCalls", {
                count: data.codeMode.activeToolCallIds.length,
              })}
            </p>
            <div className="flex flex-wrap gap-2">
              {(["foreground", "background", "queue", "all"] as const).map(
                (value) => (
                  <Button
                    key={value}
                    size="xs"
                    variant="destructive"
                    disabled={busy}
                    onClick={() => {
                      act({ type: "abort", scope: value });
                    }}
                  >
                    {t(`abort.${value}`)}
                  </Button>
                ),
              )}
            </div>
            <label className="flex items-center justify-between">
              {t("common.autoRetry")}
              <Switch
                checked={data.preferences.values.auto_retry}
                disabled={busy}
                onCheckedChange={(enabled) => {
                  act({ type: "auto_retry", enabled });
                }}
              />
            </label>
            <label className="flex items-center justify-between">
              {t("controls.autoCompact")}
              <Switch
                checked={data.preferences.values.auto_compaction}
                disabled={busy}
                onCheckedChange={(enabled) => {
                  act({ type: "auto_compaction", enabled });
                }}
              />
            </label>
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly}
                onClick={() => {
                  act({ type: "cycle_model", direction: 1 });
                }}
              >
                {t("controls.nextModel")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly}
                onClick={() => {
                  act({ type: "cycle_thinking", direction: 1 });
                }}
              >
                {t("controls.nextLevel")}
              </Button>
            </div>
            <Input
              aria-label={t("controls.instructions")}
              placeholder={t("controls.instructionsPlaceholder")}
              value={compactionFocus}
              onChange={(event) => {
                setCompactionFocus(event.target.value);
              }}
            />
          </Section>
          <Section title={t("controls.queue", { count: queue.length })}>
            {(["steer", "followUp"] as const).map((kind) => (
              <div key={kind} className="flex items-center gap-2">
                <span className="w-20 shrink-0">
                  {kind === "steer"
                    ? t("controls.steering")
                    : t("common.followUp")}
                </span>
                <ChoiceSelect
                  label={t("controls.queueMode", {
                    kind:
                      kind === "steer"
                        ? t("controls.steering")
                        : t("common.followUp"),
                  })}
                  value={
                    kind === "steer"
                      ? data.queueModes.steering
                      : data.queueModes.followUp
                  }
                  disabled={busy}
                  onValueChange={(mode: "all" | "one-at-a-time") => {
                    act({ type: "queue_mode", kind, mode });
                  }}
                  options={[
                    { value: "all", label: t("controls.all") },
                    { value: "one-at-a-time", label: t("controls.one") },
                  ]}
                />
                <Button
                  size="xs"
                  variant="ghost"
                  disabled={busy}
                  onClick={() => {
                    act({ type: "clear_queue", kind });
                  }}
                >
                  {t("controls.clear")}
                </Button>
              </div>
            ))}
            {queue.length ? (
              queue.map((entry) => (
                <div className="rounded-lg bg-muted p-3" key={entry.id}>
                  <span className="text-primary">
                    {statusLabel(t, entry.kind)} · {statusLabel(t, entry.state)}
                  </span>
                  <p className="mt-1 whitespace-pre-wrap">
                    {entry.text ||
                      t("queue.images", { count: entry.attachmentCount })}
                  </p>
                </div>
              ))
            ) : (
              <p className="text-muted-foreground">
                {t("controls.noMessages")}
              </p>
            )}
          </Section>
          <Section title={t("controls.cache")}>
            <div className="grid grid-cols-2 gap-3">
              <Metric
                label={t("controls.input")}
                value={String(
                  data.status.request?.usage?.inputTokens ??
                    t("common.unknown"),
                )}
              />
              <Metric
                label={t("controls.output")}
                value={String(
                  data.status.request?.usage?.outputTokens ??
                    t("common.unknown"),
                )}
              />
              <Metric
                label={t("controls.cacheRead")}
                value={
                  data.status.request?.usage?.cacheReadInputTokens?.toLocaleString(
                    i18n.language,
                  ) ?? t("common.unknown")
                }
              />
              <Metric
                label={t("controls.cacheWrite")}
                value={
                  data.status.request?.usage?.cacheCreationInputTokens?.toLocaleString(
                    i18n.language,
                  ) ?? t("common.unknown")
                }
              />
            </div>
            <p className="text-muted-foreground">
              {t("controls.cacheState", {
                mode: statusLabel(t, data.status.cache.policy.mode),
                state: statusLabel(t, data.status.cache.warming.state),
              })}
            </p>
            <div className="flex gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() => {
                  act({ type: "warming", enabled: false });
                }}
              >
                {t("controls.pause")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={busy}
                onClick={() => {
                  act({ type: "warming", enabled: true });
                }}
              >
                {t("controls.resume")}
              </Button>
            </div>
          </Section>
          <Section title={t("controls.trust")}>
            <p className="text-muted-foreground">{t("controls.trustNotice")}</p>
            <Button
              size="sm"
              variant="destructive"
              disabled={idleOnly}
              onClick={() => {
                act({ type: "revoke_trust" });
              }}
            >
              {t("controls.revoke")}
            </Button>
            <div className="space-y-2">
              {data.sources.map((source) => (
                <div
                  className="flex min-w-0 flex-wrap justify-between gap-1 border-b py-2"
                  key={source.field}
                >
                  <span className="font-mono">{source.field}</span>
                  <span className="break-all text-muted-foreground">
                    {statusLabel(t, source.scope)}
                    {source.path ? ` · ${source.path}` : ""}
                  </span>
                </div>
              ))}
            </div>
          </Section>
        </>
      ) : null}
      {page === "mcp" ? (
        <>
          <Section title={t("workbench.mcp")}>
            {data.mcp.servers.length ? (
              data.mcp.servers.map((server) => (
                <div
                  key={server.name}
                  className="space-y-2 rounded-lg border p-3"
                >
                  <div className="flex flex-wrap justify-between gap-2">
                    <strong>{server.name}</strong>
                    <span className="text-muted-foreground">
                      {statusLabel(t, server.state)} ·{" "}
                      {statusLabel(t, server.source.scope)} ·{" "}
                      {t("counts.tools", { count: server.tools })}
                    </span>
                  </div>
                  {server.diagnostic ? (
                    <p className="text-warning">{server.diagnostic.message}</p>
                  ) : null}
                  <ChoiceSelect<MCPExposure>
                    label={t("mcp.exposure", { name: server.name })}
                    value={server.exposure}
                    disabled={idleOnly}
                    onValueChange={(exposure) => {
                      act({
                        type: "mcp_exposure",
                        server: server.name,
                        exposure,
                      });
                    }}
                    options={[
                      { value: "direct", label: t("common.directTools") },
                      { value: "deferred", label: t("mcp.discover") },
                      { value: "code-mode", label: t("mcp.codeMode") },
                      { value: "hidden", label: t("mcp.hidden") },
                    ]}
                  />
                  <div className="flex flex-wrap gap-2">
                    {(
                      [
                        ["mcp_connect", t("mcp.connect")],
                        ["mcp_disconnect", t("mcp.disconnect")],
                        ["mcp_reload", t("mcp.reload")],
                        ["mcp_login", t("mcp.signIn")],
                        ["mcp_logout", t("mcp.signOut")],
                        ["mcp_remove", t("mcp.remove")],
                      ] as const
                    ).map(([type, title]) => (
                      <Button
                        key={type}
                        variant="outline"
                        size="xs"
                        disabled={idleOnly}
                        onClick={() => {
                          act({ type, server: server.name });
                        }}
                      >
                        {title}
                      </Button>
                    ))}
                  </div>
                </div>
              ))
            ) : (
              <p className="text-muted-foreground">{t("mcp.empty")}</p>
            )}
          </Section>
          <Section title={t("mcp.registerTitle")}>
            <Input
              aria-label={t("mcp.name")}
              placeholder={t("mcp.namePlaceholder")}
              value={serverName}
              onChange={(event) => {
                setServerName(event.target.value);
              }}
            />
            <ChoiceSelect
              label={t("mcp.transport")}
              value={transport}
              onValueChange={setTransport}
              options={[
                { value: "stdio", label: t("mcp.local") },
                { value: "http", label: t("mcp.http") },
              ]}
            />
            <Input
              aria-label={t("mcp.address")}
              placeholder={
                transport === "stdio"
                  ? t("mcp.executable")
                  : "https://example.com/mcp"
              }
              value={address}
              onChange={(event) => {
                setAddress(event.target.value);
              }}
            />
            <Textarea
              aria-label={t("mcp.config")}
              placeholder={t("mcp.configPlaceholder")}
              value={advanced}
              onChange={(event) => {
                setAdvanced(event.target.value);
              }}
              className="font-mono text-xs"
            />
            <Button
              size="sm"
              disabled={idleOnly || !serverName.trim() || !address.trim()}
              onClick={() => {
                try {
                  const config: MCPServerConfig = {
                    ...(advanced.trim()
                      ? z
                          .record(z.string(), z.unknown())
                          .parse(JSON.parse(advanced))
                      : {}),
                    name: serverName.trim(),
                    ...(transport === "stdio"
                      ? { command: address.trim() }
                      : { url: address.trim() }),
                  };
                  act(
                    data.mcp.servers.some(
                      (server) => server.name === config.name,
                    )
                      ? { type: "mcp_reload", server: config.name, config }
                      : { type: "mcp_register", config },
                  );
                } catch (error) {
                  toast.error(String(error));
                }
              }}
            >
              {data.mcp.servers.some(
                (server) => server.name === serverName.trim(),
              )
                ? t("mcp.update")
                : t("mcp.register")}
            </Button>
          </Section>
          <Section title={t("mcp.resources")}>
            <Input
              aria-label={t("mcp.resourceServer")}
              placeholder={t("mcp.namePlaceholder")}
              value={resourceServer}
              onChange={(event) => {
                setResourceServer(event.target.value);
              }}
            />
            <div className="flex gap-2">
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly || !resourceServer}
                onClick={() => {
                  act({ type: "mcp_resources", server: resourceServer });
                }}
              >
                {t("mcp.list")}
              </Button>
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly || !resourceServer}
                onClick={() => {
                  act({
                    type: "mcp_resources",
                    server: resourceServer,
                    templates: true,
                  });
                }}
              >
                {t("mcp.templates")}
              </Button>
            </div>
            <Input
              aria-label={t("mcp.uri")}
              placeholder={t("mcp.uri")}
              value={uri}
              onChange={(event) => {
                setUri(event.target.value);
              }}
            />
            <Button
              size="sm"
              disabled={idleOnly || !resourceServer || !uri}
              onClick={() => {
                act({ type: "mcp_read", server: resourceServer, uri });
              }}
            >
              {t("mcp.read")}
            </Button>
            {resourcePage &&
            result &&
            typeof result === "object" &&
            "nextCursor" in result &&
            typeof result.nextCursor === "string" ? (
              <Button
                size="sm"
                variant="outline"
                disabled={idleOnly}
                onClick={() => {
                  act({
                    type: "mcp_resources",
                    ...resourcePage,
                    cursor: result.nextCursor as string,
                  });
                }}
              >
                {t("mcp.next")}
              </Button>
            ) : null}
            {result !== undefined ? (
              <pre className="max-h-80 overflow-auto rounded-lg bg-muted p-3 break-all whitespace-pre-wrap">
                {JSON.stringify(result, null, 2)}
              </pre>
            ) : null}
          </Section>
        </>
      ) : null}
    </div>
  );
}

function Metric({
  label,
  value,
}: {
  label: string;
  value: string;
}): React.JSX.Element {
  return (
    <div className="rounded-lg bg-muted p-3">
      <p className="text-muted-foreground">{label}</p>
      <p className="mt-1 text-lg font-semibold tabular-nums">{value}</p>
    </div>
  );
}

export type { AgentState };
