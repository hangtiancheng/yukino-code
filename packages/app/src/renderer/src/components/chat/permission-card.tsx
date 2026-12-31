// Inline permission approval card. Mirrors the terminal HITL flow: shows the
// tool, its arguments, the reason the permission system flagged it, and three
// actions (allow once / allow always / deny).

import { Badge } from "@renderer/components/ui/badge";
import { Button } from "@renderer/components/ui/button";
import { Card, CardContent } from "@renderer/components/ui/card";
import { Separator } from "@renderer/components/ui/separator";
import type { ChatItem } from "@renderer/lib/chat-state";
import { i18n } from "@shared/i18n";
import type { PermissionResponse } from "@shared/ipc-types";
import { cn } from "cn";
import { ShieldAlertIcon, ChevronDownIcon } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";

type PermissionItem = Extract<ChatItem, { kind: "permission" }>;

function formatArgs(args: Record<string, unknown>): string {
  try {
    return JSON.stringify(args, null, 2);
  } catch {
    // Circular structures can't be stringified; String(args) would just
    // print "[object Object]", so surface the failure explicitly.
    return i18n.t("permission.unserializable");
  }
}

export function PermissionCard({
  item,
  onRespond,
}: {
  item: PermissionItem;
  onRespond: (id: string, response: PermissionResponse) => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const [showArgs, setShowArgs] = useState(false);
  const resolved = item.response !== null;
  const { payload } = item;

  return (
    <Card
      className={cn(
        "w-full max-w-2xl gap-0 rounded-2xl bg-surface py-0 ring-warning/30",
        resolved && "opacity-70",
      )}
    >
      <CardContent className="flex flex-col gap-3 p-4">
        <div className="flex items-start gap-3">
          <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-warning/12 text-warning">
            <ShieldAlertIcon className="size-4" />
          </span>
          <div className="flex min-w-0 flex-1 flex-col gap-1">
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <span className="text-sm font-medium wrap-anywhere">
                {payload.toolName}
              </span>
              <Badge variant="secondary" className="text-[10px]">
                {item.response
                  ? t(`permission.${item.response}`)
                  : t("permission.pending")}
              </Badge>
              {payload.source ? (
                <Badge
                  variant="outline"
                  className="ml-auto h-auto max-w-full py-0.5 text-[10px] wrap-anywhere whitespace-normal"
                >
                  {payload.source.agentName}
                </Badge>
              ) : null}
            </div>
            {payload.reason ? (
              <p className="text-xs leading-relaxed wrap-anywhere text-muted-foreground">
                {payload.reason}
              </p>
            ) : null}
          </div>
        </div>

        <button
          type="button"
          onClick={() => {
            setShowArgs((value) => !value);
          }}
          className="flex w-fit items-center gap-1 text-xs text-muted-foreground transition-colors hover:text-foreground"
        >
          <ChevronDownIcon
            className={cn(
              "size-3.5 transition-transform",
              showArgs && "rotate-180",
            )}
          />
          {showArgs ? t("permission.hide") : t("permission.show")}
        </button>

        {showArgs ? (
          <pre className="max-h-52 overflow-auto rounded-md bg-muted/60 p-3 font-mono text-xs wrap-anywhere whitespace-pre-wrap">
            {formatArgs(payload.args)}
          </pre>
        ) : null}

        {payload.rememberPatterns?.length ? (
          <div className="flex flex-wrap gap-1">
            {payload.rememberPatterns.map((pattern) => (
              <Badge
                key={pattern}
                variant="outline"
                className="h-auto max-w-full rounded-md font-mono text-[10px] wrap-anywhere whitespace-normal"
              >
                {pattern}
              </Badge>
            ))}
          </div>
        ) : null}

        <Separator />

        {item.response ? (
          <div
            className={cn(
              "text-xs font-medium",
              item.response === "deny"
                ? "text-destructive"
                : "text-muted-foreground",
            )}
          >
            {t(`permission.${item.response}`)}
          </div>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <Button
              size="sm"
              onClick={() => {
                onRespond(payload.id, "allow");
              }}
            >
              {t("permission.once")}
            </Button>
            <Button
              size="sm"
              variant="secondary"
              onClick={() => {
                onRespond(payload.id, "allowAlways");
              }}
            >
              {t("permission.always")}
            </Button>
            <Button
              size="sm"
              variant="ghost"
              className="ml-auto text-destructive hover:text-destructive"
              onClick={() => {
                onRespond(payload.id, "deny");
              }}
            >
              {t("permission.reject")}
            </Button>
          </div>
        )}
      </CardContent>
    </Card>
  );
}
