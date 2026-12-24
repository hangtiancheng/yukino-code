import {
  ArrowDownIcon,
  ArrowUpIcon,
  BrainIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  CircleGaugeIcon,
  CpuIcon,
  DatabaseIcon,
  ShieldCheckIcon,
  ShieldIcon,
} from "lucide-react";
import { memo } from "react";

import { Button } from "#/components/ui/button.js";
import {
  Collapsible,
  CollapsibleTrigger,
  CollapsibleContent,
} from "#/components/ui/collapsible.js";
import type { ConnectionStatus, RuntimeStatus, UsagePayload } from "#/types.js";
import { formatRuntimeStatus } from "@/runtime/status.js";
import { contextStatus, permissionModeStatus } from "@/theme/status.js";
import { formatTokens } from "@/utils/format.js";

interface ModelControlsProps {
  connection: ConnectionStatus;
  model: string;
  provider: string;
  permissionMode: string;
  thinkingLevel: string;
  onCycleMode: () => void;
  onOpenModelPicker: () => void;
  onOpenThinkingPicker: () => void;
}

const toneClass = {
  warning: "text-warning",
  error: "text-error",
  success: "text-success",
  dim: "text-muted",
};

export function ModelControls(props: ModelControlsProps) {
  const mode = permissionModeStatus(props.permissionMode);
  const offline = props.connection !== "connected";
  return (
    <div className="flex min-w-0 flex-1 items-center gap-0.5 text-muted sm:gap-1">
      {props.model && (
        <Button
          variant="ghost"
          size="lg"
          onClick={props.onOpenModelPicker}
          disabled={offline}
          title={`${props.provider}/${props.model} — switch model`}
          className="min-w-0 shrink px-1 text-[13px] text-foreground sm:px-2"
        >
          <CpuIcon className="hidden text-muted sm:block" />
          <span className="truncate">{props.model}</span>
          <ChevronDownIcon className="size-3.5 text-muted" />
        </Button>
      )}
      {props.thinkingLevel && (
        <Button
          variant="ghost"
          size="lg"
          disabled={offline}
          onClick={props.onOpenThinkingPicker}
          className="gap-1 px-1 text-xs capitalize sm:px-2"
          aria-label={`Thinking level ${props.thinkingLevel}`}
          title={`Change thinking level (${props.thinkingLevel})`}
        >
          <BrainIcon />
          <span className="max-xs:sr-only">{props.thinkingLevel}</span>
        </Button>
      )}
      {props.permissionMode && (
        <Button
          variant="ghost"
          size="lg"
          onClick={props.onCycleMode}
          disabled={offline}
          aria-label={`Permission mode ${mode.label}`}
          title="Cycle permission mode"
          className={`ml-auto gap-1 px-1 text-xs sm:px-2 ${toneClass[mode.tone]}`}
        >
          <ShieldIcon className="max-xs:hidden" />
          {mode.label}
        </Button>
      )}
    </div>
  );
}

interface StatusBarProps {
  usage: UsagePayload | null;
  runtimeStatus: RuntimeStatus | null;
  onWarmingControl: (action: "stop" | "resume") => void;
  sandboxEnabled: boolean;
  sandboxAutoAllow: boolean;
}

export const StatusBar = memo(function StatusBar({
  usage,
  runtimeStatus,
  sandboxEnabled,
  sandboxAutoAllow,
  onWarmingControl,
}: StatusBarProps) {
  const context = contextStatus(
    usage?.contextTokens ?? 0,
    usage?.contextWindow ?? 0,
  );
  const paused = runtimeStatus?.cache.warming.state === "paused";
  return (
    <footer className="chat-width shrink-0 pt-1.5 pb-2 text-xs text-muted tabular-nums sm:pt-2 sm:pb-4">
      <Collapsible>
        <div className="flex min-h-7 flex-wrap items-center gap-x-3 gap-y-1 px-1 sm:px-3">
          {usage && (
            <div
              className="flex items-center gap-1"
              aria-label="Input and output tokens"
            >
              <ArrowUpIcon className="size-3" />
              {formatTokens(usage.inputTokens)}
              <ArrowDownIcon className="ml-1 size-3" />
              {formatTokens(usage.outputTokens)}
            </div>
          )}
          {context.label && (
            <span
              title="Context window usage"
              className={`flex items-center gap-1.5 ${toneClass[context.tone]}`}
            >
              <CircleGaugeIcon className="size-3.5" />
              {context.label}
            </span>
          )}
          {sandboxEnabled && (
            <span
              className="flex items-center gap-1 text-success"
              title={`Sandbox: ${sandboxAutoAllow ? "auto-allow" : "manual permissions"}`}
            >
              <ShieldCheckIcon className="size-3.5" />
              <span className="max-sm:sr-only">Sandbox</span>
            </span>
          )}
          {runtimeStatus && (
            <CollapsibleTrigger
              render={
                <Button
                  variant="ghost"
                  size="sm"
                  className="group ml-auto px-1 text-xs"
                />
              }
            >
              <DatabaseIcon />
              <span>
                <span className="max-sm:sr-only">Cache warming: </span>
                {runtimeStatus.cache.warming.state}
              </span>
              <ChevronUpIcon className="group-aria-expanded:rotate-180" />
            </CollapsibleTrigger>
          )}
        </div>
        {runtimeStatus && (
          <CollapsibleContent className="mt-1 rounded-xl border border-border bg-panel p-3">
            {runtimeStatus.cache.warmingMode !== "off" && (
              <Button
                variant="outline"
                size="sm"
                className="mb-2"
                onClick={() => {
                  onWarmingControl(paused ? "resume" : "stop");
                }}
                title="Controls cache warming only"
              >
                {paused ? "Resume warming" : "Stop warming"}
              </Button>
            )}
            <pre
              tabIndex={0}
              className="max-h-[25dvh] overflow-auto whitespace-pre-wrap"
            >
              {formatRuntimeStatus(runtimeStatus)}
            </pre>
          </CollapsibleContent>
        )}
      </Collapsible>
    </footer>
  );
});
