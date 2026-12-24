import { Button } from "@renderer/components/ui/button";
import { Input } from "@renderer/components/ui/input";
import { ChoiceSelect } from "@renderer/components/ui/select";
import { statusLabel } from "@shared/i18n";
import type { RuntimeAction, RuntimeSnapshot } from "@shared/workspace-types";
import {
  BrainCircuitIcon,
  CheckIcon,
  DatabaseIcon,
  FileCogIcon,
  PlugIcon,
  RefreshCwIcon,
  SearchIcon,
  ShieldCheckIcon,
  SparklesIcon,
  WrenchIcon,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";

export function RuntimeCapabilities({
  data,
  page,
  disabled,
  busy,
  onAction,
  onPrompt,
}: {
  data: RuntimeSnapshot;
  page: "capabilities" | "context";
  disabled: boolean;
  busy: boolean;
  onAction: (action: RuntimeAction) => void;
  onPrompt: (value: string) => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const [search, setSearch] = useState("");
  const matches = (text: string): boolean =>
    text.toLowerCase().includes(search.toLowerCase());
  return (
    <div className="flex flex-col gap-5.5">
      {page === "capabilities" ? (
        <>
          <div className="flex items-center gap-2 text-muted-foreground [&>svg]:size-3.75">
            <SearchIcon />
            <Input
              className="text-[11px] md:text-[11px]"
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
              }}
              aria-label={t("capabilities.search")}
              placeholder={t("capabilities.placeholder")}
            />
          </div>
          <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
            <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
              <SparklesIcon />
              {t("common.skills")}
              <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
                {data.skills.length}
              </span>
              <Button
                className="ml-auto"
                size="icon-sm"
                variant="ghost"
                disabled={disabled || busy}
                aria-label={t("capabilities.reload")}
                onClick={() => {
                  onAction({ type: "reload_skills" });
                }}
              >
                <RefreshCwIcon />
              </Button>
            </h3>
            {data.skills.length ? (
              data.skills
                .filter((skill) =>
                  matches(`${skill.name} ${skill.description}`),
                )
                .map((skill) => (
                  <button
                    className="flex w-full flex-col gap-1.25 rounded-[9px] border border-border p-3 text-left transition-colors hover:bg-background"
                    key={skill.name}
                    disabled={disabled}
                    onClick={() => {
                      onPrompt(`/${skill.name}`);
                    }}
                  >
                    <strong className="flex min-w-0 flex-wrap items-center gap-2 text-xs font-medium text-accent-foreground">
                      <span className="min-w-0 flex-1 wrap-anywhere">
                        /{skill.name}
                      </span>
                      {data.activeSkills.includes(skill.name) ? (
                        <span className="ml-auto inline-flex shrink-0 items-center gap-1 text-[10px] text-success [&_svg]:size-3">
                          <CheckIcon />
                          {t("capabilities.active")}
                        </span>
                      ) : null}
                    </strong>
                    <span className="text-[10px] leading-[1.7] text-muted-foreground">
                      {skill.description}
                    </span>
                  </button>
                ))
            ) : (
              <p className="py-2 text-[11px] text-muted-foreground">
                {t("capabilities.empty")}
              </p>
            )}
          </section>
          <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
            <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
              <WrenchIcon />
              {t("capabilities.tools")}
              <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
                {data.tools.length}
              </span>
            </h3>
            <div className="grid grid-cols-2 gap-2 @max-[400px]/workbench:grid-cols-1 [&_details]:min-w-0 [&_details]:self-start [&_details]:overflow-hidden [&_details]:rounded-lg [&_details]:border [&_details]:border-border [&_details]:bg-background [&_p]:max-h-45 [&_p]:overflow-y-auto [&_p]:px-3 [&_p]:pb-3 [&_p]:text-[11px] [&_p]:leading-relaxed [&_p]:wrap-anywhere [&_p]:whitespace-pre-wrap [&_p]:text-muted-foreground [&_summary]:flex [&_summary]:cursor-pointer [&_summary]:items-center [&_summary]:gap-2 [&_summary]:p-3 [&_summary]:text-[11px] [&_summary]:wrap-anywhere [&_summary>svg]:size-3 [&_summary>svg]:shrink-0 [&_summary>svg]:text-muted-foreground">
              {data.tools
                .filter((name) =>
                  matches(`${name} ${data.toolDescriptions[name]}`),
                )
                .map((name) => (
                  <details key={name}>
                    <summary>
                      <WrenchIcon />
                      {name}
                    </summary>
                    <p>{data.toolDescriptions[name]}</p>
                  </details>
                ))}
            </div>
          </section>
        </>
      ) : (
        <>
          <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
            <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
              <PlugIcon />
              MCP
              <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
                {data.mcpServers.length}
              </span>
              <Button
                variant="ghost"
                size="icon-sm"
                className="ml-auto"
                aria-label={t("capabilities.reconnect")}
                disabled={disabled || busy}
                onClick={() => {
                  onAction({ type: "reload_mcp" });
                }}
              >
                <RefreshCwIcon />
              </Button>
            </h3>
            {data.mcpServers.length ? (
              data.mcpServers.map((name) => (
                <div
                  className="flex min-w-0 items-center gap-2.5 border-b border-border py-3 text-xs"
                  key={name}
                >
                  <span className="inline-block size-1.5 shrink-0 rounded-full bg-success" />
                  <strong
                    className="min-w-0 flex-1 truncate font-medium"
                    title={name}
                  >
                    {name}
                  </strong>
                  <span className="ml-auto shrink-0 text-[11px] text-success">
                    {t("capabilities.connected")}
                  </span>
                </div>
              ))
            ) : (
              <p className="py-2 text-[11px] text-muted-foreground">
                {t("capabilities.disconnected")}
              </p>
            )}
          </section>
          <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
            <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
              <DatabaseIcon />
              {t("capabilities.memory")}
              <span className="inline-flex rounded-[5px] bg-muted px-1.5 py-0.5 text-[9px] font-normal text-muted-foreground tabular-nums">
                {data.memoryEnabled ? data.memories.length : t("common.off")}
              </span>
            </h3>
            {data.memories.length ? (
              data.memories.map((memory) => (
                <details
                  className="min-w-0 border-b border-border pb-3 [&_summary]:flex [&_summary]:cursor-pointer [&_summary]:items-center [&_summary]:gap-2.5 [&_summary]:text-xs [&_summary_span]:ml-auto [&_summary_span]:shrink-0 [&_summary_span]:text-[10px] [&_summary_span]:text-muted-foreground [&_summary_strong]:min-w-0 [&_summary_strong]:flex-1 [&_summary_strong]:font-medium [&>p]:mt-2 [&>p]:text-[11px] [&>p]:leading-relaxed [&>p]:text-muted-foreground"
                  key={memory.name}
                >
                  <summary>
                    <strong>{memory.name}</strong>
                    <span>{statusLabel(t, memory.type)}</span>
                  </summary>
                  <p>{memory.description}</p>
                  <pre className="mt-2.5 max-h-65 overflow-auto rounded-[7px] border border-border bg-background p-3 font-mono text-[10px] leading-[1.7] wrap-anywhere whitespace-pre-wrap">
                    {memory.content}
                  </pre>
                </details>
              ))
            ) : (
              <p className="py-2 text-[11px] text-muted-foreground">
                {t("capabilities.noMemories")}
              </p>
            )}
          </section>
          <section className="flex min-w-0 flex-col gap-3 [&+&]:border-t [&+&]:border-border [&+&]:pt-5.5">
            <h3 className="mb-0.5 flex min-h-6.25 items-center gap-2 text-xs font-semibold [&>svg]:size-3.75 [&>svg]:shrink-0 [&>svg]:text-accent-foreground">
              <ShieldCheckIcon />
              {t("capabilities.environment")}
            </h3>
            <div className="flex min-w-0 flex-wrap items-center gap-2.5 border-b border-border py-3 text-xs">
              <ShieldCheckIcon className="size-4 shrink-0 text-muted-foreground" />
              <span>{t("capabilities.sandbox")}</span>
              <ChoiceSelect
                label={t("capabilities.sandboxMode")}
                className="ml-auto max-w-full text-xs"
                disabled={disabled || busy}
                value={
                  !data.sandbox.enabled
                    ? "off"
                    : data.sandbox.autoAllow
                      ? "auto"
                      : "manual"
                }
                onValueChange={(mode) => {
                  onAction({ type: "sandbox", mode });
                }}
                options={[
                  { value: "off", label: t("common.off") },
                  { value: "manual", label: t("capabilities.ask") },
                  { value: "auto", label: t("capabilities.auto") },
                ]}
              />
            </div>
            <div className="flex min-w-0 flex-wrap items-center gap-2.5 border-b border-border py-3 text-xs">
              <BrainCircuitIcon className="size-4 shrink-0 text-muted-foreground" />
              <span>{t("capabilities.coordinator")}</span>
              <span className="ml-auto text-xs text-muted-foreground">
                {data.coordinator
                  ? t("capabilities.enabled")
                  : t("capabilities.disabled")}
              </span>
            </div>
            <div className="flex min-w-0 flex-wrap items-center gap-2.5 border-b border-border py-3 text-xs">
              <FileCogIcon className="size-4 shrink-0 text-muted-foreground" />
              <span>{t("capabilities.hooks")}</span>
              <span className="ml-auto text-xs text-muted-foreground">
                {data.hooks
                  ? t("capabilities.loaded")
                  : t("capabilities.unconfigured")}
              </span>
            </div>
          </section>
          <div className="flex gap-2">
            <Button
              variant="outline"
              size="sm"
              disabled={disabled}
              onClick={() => {
                onPrompt("/compact");
              }}
            >
              <BrainCircuitIcon />
              {t("common.compact")}
            </Button>
          </div>
        </>
      )}
    </div>
  );
}
