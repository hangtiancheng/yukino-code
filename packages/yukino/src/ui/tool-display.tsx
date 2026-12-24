import { Box, Text } from "ink";

import { isShellTool } from "@/theme/tool-preview.js";
import { isDiffTool } from "@/tools/is-diff-tool.js";
import { THEME } from "@/ui/constants.js";
import { DiffLines } from "@/ui/diff-render.js";
import {
  expandTabs,
  plainTerminalLine,
  truncateToWidth,
  visibleWidth,
  wrapToLines,
} from "@/ui/terminal-text.js";
import { formatToolOutputPreview } from "@/ui/tool-preview.js";
import { useTerminalDimensions } from "@/ui/use-terminal-layout.js";
import { formatToolArgs, plainTerminalText } from "@/utils/index.js";

export type ToolCardStatus = "running" | "completed" | "failed" | "stopped";

export interface ToolBlockInfo {
  toolId: string;
  toolName: string;
  args: Record<string, unknown>;
  output?: string;
  progress?: string;
  status?: ToolCardStatus;
  isError?: boolean;
  elapsed?: number;
  loading?: boolean;
}

interface ToolCardProps {
  toolName: string;
  argsSummary: string;
  output?: string;
  progress?: string;
  status?: ToolCardStatus;
  isError?: boolean;
  elapsed?: number;
  loading?: boolean;
  expanded?: boolean;
}

export function ToolCard({
  toolName,
  argsSummary,
  output,
  progress,
  status,
  isError,
  elapsed,
  loading,
  expanded = false,
}: ToolCardProps) {
  const { columns: width } = useTerminalDimensions();
  const padding = width > 2 ? 1 : 0;
  const contentWidth = width - padding * 2;
  const resolvedStatus =
    status ?? (loading ? "running" : isError ? "failed" : undefined);
  const backgroundColor =
    resolvedStatus === "running"
      ? THEME.toolPendingBg
      : resolvedStatus === "failed"
        ? THEME.toolErrorBg
        : resolvedStatus === "stopped"
          ? THEME.toolStoppedBg
          : THEME.toolSuccessBg;
  const shell = isShellTool(toolName);
  const title = shell
    ? expandTabs(
        plainTerminalText(
          `${toolName.toLowerCase() === "bash" ? "$" : ">"} ${argsSummary}`,
        ),
      )
    : plainTerminalLine(`${toolName}${argsSummary ? ` ${argsSummary}` : ""}`);
  const statusColor =
    resolvedStatus === "running"
      ? THEME.accent
      : resolvedStatus === "failed"
        ? THEME.error
        : resolvedStatus === "stopped"
          ? THEME.warning
          : THEME.success;
  const statusLabel = resolvedStatus
    ? `${resolvedStatus === "running" ? "●" : resolvedStatus === "failed" ? "✗" : resolvedStatus === "stopped" ? "–" : "✓"} ${resolvedStatus}`
    : "";
  const timing =
    elapsed !== undefined && elapsed > 0 ? `${elapsed.toFixed(1)}s` : "";
  const metadata = [statusLabel, timing].filter(Boolean).join(" · ");
  const inlineMetadata =
    metadata &&
    contentWidth >= visibleWidth(metadata) + 4 &&
    (!shell ||
      (!title.includes("\n") &&
        visibleWidth(title) + visibleWidth(metadata) + 2 <= contentWidth));
  const titleWidth = inlineMetadata
    ? contentWidth - visibleWidth(metadata) - 2
    : contentWidth;
  const preview = output
    ? expanded
      ? expandTabs(plainTerminalText(output).trimEnd())
      : formatToolOutputPreview(toolName, output, contentWidth)
    : "";
  // A wide grapheme cannot fit in a one-column terminal, even with hard wrapping.
  const shown =
    contentWidth === 1
      ? wrapToLines(preview, contentWidth)
          .map((line) => truncateToWidth(line, contentWidth))
          .join("\n")
      : preview;
  const metadataDetail = (
    <Text color={statusColor}>
      {wrapToLines(metadata, contentWidth).join("\n")}
    </Text>
  );

  return (
    <Box
      backgroundColor={backgroundColor}
      flexDirection="column"
      marginTop={1}
      paddingX={padding}
      paddingY={1}
      width={width}
    >
      <Text wrap={shell ? "wrap" : "truncate-end"}>
        <Text bold color={THEME.toolTitle}>
          {shell
            ? wrapToLines(title, titleWidth)
                .map((line) => truncateToWidth(line, titleWidth))
                .join("\n")
            : truncateToWidth(title, titleWidth)}
        </Text>
        {inlineMetadata ? "  " : ""}
        {inlineMetadata ? metadataDetail : null}
      </Text>
      {metadata && !inlineMetadata ? metadataDetail : null}
      {progress ? (
        <Text color={THEME.toolOutput} wrap="truncate-end">
          {truncateToWidth(plainTerminalLine(progress), contentWidth)}
        </Text>
      ) : null}
      {shown ? (
        isDiffTool(toolName) ? (
          <DiffLines text={shown} />
        ) : (
          <Text color={THEME.toolOutput}>{shown}</Text>
        )
      ) : null}
    </Box>
  );
}

export function ToolBlock({
  tool,
  expanded = false,
}: {
  tool: ToolBlockInfo;
  expanded?: boolean;
}) {
  return (
    <ToolCard
      {...tool}
      argsSummary={formatToolArgs(tool.args)}
      expanded={expanded}
    />
  );
}
