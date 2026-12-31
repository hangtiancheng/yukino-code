import { Collapsible } from "#/components/collapsible.js";
import { DiffLines } from "#/components/diff-lines.js";
import { McpAppView } from "#/components/mcp-app.js";
import { STATUS_META } from "#/constants.js";
import { argsPreview, formatArgs } from "#/lib/format.js";
import type { ToolItem } from "#/types.js";
import { isShellTool, toolOutputPreview } from "@/theme/tool-preview.js";
import { isDiffTool } from "@/tools/is-diff-tool.js";

interface ToolBlockProps {
  item: ToolItem;
}

export function ToolBlock({ item }: ToolBlockProps) {
  const meta = STATUS_META[item.status];
  const statusText =
    item.status === "running"
      ? meta.label
      : `${meta.label} ${item.elapsed.toFixed(1)}s`;
  const preview = argsPreview(item.args);
  const output = item.output;
  const shell = isShellTool(item.toolName);
  const { text: previewText, hidden } = toolOutputPreview(
    item.toolName,
    output,
  );
  const diff = isDiffTool(item.toolName);
  const previewOutput = diff ? <DiffLines text={previewText} /> : previewText;

  return (
    <>
      <Collapsible
        className={meta.panel}
        preview={
          output && (
            <>
              {previewOutput}
              {hidden > 0 && (
                <p className="mt-1 text-dim">
                  … ({String(hidden)} more lines, click to expand)
                </p>
              )}
            </>
          )
        }
        header={
          <>
            <span className="max-w-[45%] shrink-0 truncate font-semibold text-bright">
              {shell
                ? item.toolName.toLowerCase() === "bash"
                  ? "$"
                  : ">"
                : item.toolName}
            </span>
            {preview && (
              <span className="ml-0.5 max-w-105 min-w-0 overflow-hidden font-mono text-xs text-ellipsis whitespace-nowrap text-tool-output">
                {preview}
              </span>
            )}
            <span
              className={`ml-auto shrink-0 rounded-md px-2 py-0.5 font-mono text-[11px] tabular-nums ${meta.pill}`}
            >
              {statusText}
            </span>
          </>
        }
      >
        {item.args && <ToolArguments args={item.args} />}
        {output && (diff ? <DiffLines text={output} /> : <div>{output}</div>)}
      </Collapsible>
      {item.mcpApp && <McpAppView appId={item.toolId} app={item.mcpApp} />}
    </>
  );
}

function ToolArguments({ args }: { args: ToolItem["args"] }) {
  return (
    <div className="mb-2 text-muted">
      Args:{"\n"}
      {formatArgs(args)}
    </div>
  );
}
