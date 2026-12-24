// Renders a single tool invocation as a collapsible Trace row: an inline
// status line plus, when expanded, the arguments and output.

import { Badge } from "@renderer/components/ui/badge";
import { Spinner } from "@renderer/components/ui/spinner";
import {
  TraceIcon,
  TraceLine,
  TraceCollapsible,
  TraceCollapsibleContent,
  TraceCollapsibleTrigger,
} from "@renderer/components/ui/trace";
import type { ChatItem } from "@renderer/lib/chat-state";
import { usePreferences } from "@renderer/lib/preferences";
import { cn } from "cn";
import {
  CheckIcon,
  CircleDotIcon,
  FileTextIcon,
  WrenchIcon,
  XIcon,
} from "lucide-react";
import { lazy, Suspense, useMemo, useState } from "react";
import { useTranslation } from "react-i18next";

const McpAppView = lazy(() =>
  import("./mcp-app").then((module) => ({ default: module.McpAppView })),
);

type ToolItem = Extract<ChatItem, { kind: "tool" }>;

/** A short, human summary of the tool call for the collapsed line. */
function toolSummary(name: string, args: Record<string, unknown>): string {
  const pick = (key: string): string => {
    const value = args[key];
    if (typeof value === "string" && value.length > 0) {
      return value;
    }
    return "";
  };
  switch (name) {
    case "Bash":
      return pick("command");
    case "ReadFile":
    case "EditFile":
    case "WriteFile":
      return pick("file_path") || pick("notebook_path");
    case "Grep":
      return pick("pattern");
    case "Glob":
      return pick("pattern");
    case "WebFetch":
      return pick("url");
    case "Agent":
      return pick("description") || pick("subagent_type");
    default:
      return "";
  }
}

function formatJson(value: unknown): string {
  try {
    return JSON.stringify(value, null, 2);
  } catch {
    return String(value);
  }
}

export function ToolCard({ item }: { item: ToolItem }): React.JSX.Element {
  const { t } = useTranslation();

  const { display } = usePreferences();
  const [expanded, setExpanded] = useState<boolean | undefined>();
  const open = expanded ?? display.expanded_tools;
  const summary = toolSummary(item.toolName, item.args);
  const formattedArgs = useMemo(
    () => (open ? formatJson(item.args) : ""),
    [open, item.args],
  );
  const status = item.running ? "running" : item.isError ? "error" : undefined;

  return (
    <div>
      <TraceCollapsible open={open} onOpenChange={setExpanded}>
        <TraceCollapsibleTrigger className="w-full max-w-full rounded-lg border border-border/70 bg-surface px-2.5 py-1.5 hover:bg-accent/65">
          <TraceLine status={status} className="w-full">
            <TraceIcon>
              {item.running ? (
                <Spinner className="text-accent-foreground" />
              ) : item.isError ? (
                <XIcon className="text-destructive" />
              ) : (
                <CheckIcon className="text-success" />
              )}
            </TraceIcon>
            <span data-slot="trace-title" className="min-w-0 flex-1 truncate">
              {item.toolName}
              {summary ? (
                <span className="text-muted-foreground"> · {summary}</span>
              ) : null}
            </span>
            {typeof item.elapsed === "number" && item.elapsed > 0 ? (
              <span className="shrink-0 text-xs tabular-nums">
                {t("tool.elapsed", { seconds: item.elapsed.toFixed(1) })}
              </span>
            ) : null}
          </TraceLine>
        </TraceCollapsibleTrigger>

        <TraceCollapsibleContent className="font-mono text-xs leading-relaxed">
          <div className="flex flex-col gap-3">
            <div className="flex flex-col gap-1">
              <span className="flex items-center gap-1.5 font-sans text-xs font-medium text-muted-foreground">
                <FileTextIcon className="size-3" /> {t("tool.arguments")}
              </span>
              <pre className="max-h-52 overflow-auto rounded-lg bg-surface p-3 wrap-break-word whitespace-pre-wrap">
                {formattedArgs}
              </pre>
            </div>
            {item.output !== null ? (
              <div className="flex flex-col gap-1">
                <span className="flex items-center gap-1.5 font-sans text-xs font-medium text-muted-foreground">
                  {item.isError ? (
                    <XIcon className="size-3 text-destructive" />
                  ) : (
                    <CircleDotIcon className="size-3" />
                  )}
                  {t("tool.output")}
                  {item.isError ? (
                    <Badge variant="destructive" className="ml-auto">
                      {t("tool.error")}
                    </Badge>
                  ) : null}
                </span>
                <pre
                  className={cn(
                    "max-h-64 overflow-auto rounded-lg bg-surface p-3 wrap-break-word whitespace-pre-wrap",
                    item.isError && "text-destructive",
                  )}
                >
                  {item.output}
                </pre>
              </div>
            ) : (
              <div className="flex items-center gap-2 text-muted-foreground">
                <WrenchIcon className="size-3.5" /> {t("common.running")}
              </div>
            )}
          </div>
        </TraceCollapsibleContent>
      </TraceCollapsible>
      {item.contentBlocks?.map((block, index) =>
        block.type === "image" && block.source.type === "base64" ? (
          <img
            key={index}
            src={`data:${block.source.media_type};base64,${block.source.data}`}
            alt={t("tool.image", { name: item.toolName })}
            className="my-3 max-h-96 max-w-full rounded-lg border object-contain"
          />
        ) : null,
      )}
      {item.mcpApp ? (
        <Suspense fallback={<Spinner />}>
          <McpAppView appId={item.toolId} app={item.mcpApp} />
        </Suspense>
      ) : null}
    </div>
  );
}
