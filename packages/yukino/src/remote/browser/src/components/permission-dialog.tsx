import { useId } from "react";

import { Button } from "#/components/ui/button.js";
import { RESPONSE_LABEL, RESPONSE_OPTIONS } from "#/constants.js";
import type { PermissionItem, PermissionResponse } from "#/types.js";

interface PermissionDialogProps {
  item: PermissionItem;
  connected: boolean;
  onRespond: (id: string, response: PermissionResponse) => void;
}

export function PermissionDialog({
  item,
  connected,
  onRespond,
}: PermissionDialogProps) {
  const titleId = useId();
  if (item.responded) {
    return (
      <div className="request-result">
        <span className="font-mono">{item.toolName}</span>
        <span
          className={`text-xs ${item.response === "deny" ? "text-error" : item.response ? "text-success" : ""}`}
        >
          {RESPONSE_LABEL[item.response ?? ""] ?? "Request closed"}
        </span>
      </div>
    );
  }
  return (
    <section
      id={item.id}
      aria-labelledby={titleId}
      tabIndex={-1}
      className="request-panel request-panel--permission"
    >
      <h2 id={titleId} className="request-title">
        Allow <span className="font-mono">{item.toolName}</span>?
      </h2>
      <div className="mt-2 font-mono text-xs leading-relaxed whitespace-pre-wrap text-foreground">
        {item.description}
      </div>
      {!!item.rememberPatterns?.length && (
        <dl className="mt-3 border-t border-border pt-3 text-xs">
          <dt className="mb-1 text-muted">
            Scopes to remember for all project agents
          </dt>
          {item.rememberPatterns.map((pattern) => (
            <dd
              key={pattern}
              className="font-mono whitespace-pre-wrap text-foreground"
            >
              {pattern}
            </dd>
          ))}
        </dl>
      )}
      {!connected && (
        <p className="mt-2 text-sm text-warning">Waiting for the connection…</p>
      )}
      <div className="mt-4 flex flex-wrap gap-2">
        {RESPONSE_OPTIONS.filter(
          (option) =>
            option.value !== "allowAlways" ||
            (item.rememberPatterns?.length ?? 0) > 0,
        ).map((opt) => (
          <Button
            key={opt.value}
            type="button"
            disabled={!connected}
            onClick={() => {
              onRespond(item.id, opt.value);
            }}
            className={`min-h-10 cursor-pointer px-3 text-[13px] font-semibold whitespace-normal transition-colors ${opt.className}`}
          >
            {opt.label}
          </Button>
        ))}
      </div>
    </section>
  );
}
