import { Box, Text } from "ink";
import type { DOMElement } from "ink";
import type { ReactNode, RefObject } from "react";

import { THEME } from "@/ui/constants.js";
import { selectorChrome } from "@/ui/selector-layout.js";
import { ContentViewport } from "@/ui/terminal-layout.js";
import {
  plainTerminalLine,
  truncateToWidth,
  visibleWidth,
} from "@/ui/terminal-text.js";
import {
  AvailableRows,
  useAvailableRows,
  useTerminalDimensions,
} from "@/ui/use-terminal-layout.js";

function fitHint(hint: string, width: number): string {
  const full = plainTerminalLine(hint);
  const compact = full.replace(/Escape/g, "Esc").replace(/ navigate/g, "");
  const actions = compact
    .split(" · ")
    .filter((part) => /Enter|Esc|help/.test(part));
  const keys = actions.map((part) => part.split(" ")[0]).join(" / ");
  return truncateToWidth(
    [full, compact, actions.join(" · "), keys].find(
      (text) => text && visibleWidth(text) <= width,
    ) ??
      (keys || compact),
    width,
  );
}

interface SelectorFrameProps {
  children: ReactNode;
  hint: string;
  subtitle?: string;
  title?: string;
  width?: number;
  rows?: number;
  focusRef?: RefObject<DOMElement | null>;
}

export function SelectorFrame({
  children,
  hint,
  subtitle,
  title,
  width,
  rows: requestedRows,
  focusRef,
}: SelectorFrameProps) {
  const { columns } = useTerminalDimensions();
  const availableRows = useAvailableRows();
  const rows = Math.max(0, requestedRows ?? availableRows);
  const chrome = selectorChrome(rows, Boolean(subtitle), Boolean(title));
  const frameWidth = Math.max(1, width ?? columns);
  const padding = frameWidth > 2 ? 1 : 0;
  const contentWidth = frameWidth - padding * 2;
  const rule = "─".repeat(Math.max(0, frameWidth - 2));
  const singleLine = (text: string) =>
    truncateToWidth(plainTerminalLine(text), contentWidth);

  return (
    <Box
      flexDirection="column"
      flexShrink={0}
      width={frameWidth}
      display={rows > 0 ? "flex" : "none"}
    >
      {chrome.borders && (
        <Text color={THEME.border} wrap="truncate-end">
          {frameWidth >= 2 ? `╭${rule}╮` : "─"}
        </Text>
      )}
      <Box flexDirection="column" paddingX={padding}>
        {chrome.title && title && (
          <Text bold color={THEME.customMessageLabel} wrap="truncate-end">
            {singleLine(title)}
          </Text>
        )}
        {chrome.detail && subtitle ? (
          <Text color={THEME.muted} wrap="truncate-end">
            {singleLine(subtitle)}
          </Text>
        ) : null}
        <Box flexDirection="column" marginTop={chrome.gap ? 1 : 0}>
          <AvailableRows value={Math.max(0, rows - chrome.height)}>
            <ContentViewport rows={rows - chrome.height} focusRef={focusRef}>
              {children}
            </ContentViewport>
          </AvailableRows>
        </Box>
        {chrome.hint && (
          <Text color={THEME.dim} wrap="truncate-end">
            {fitHint(hint, contentWidth)}
          </Text>
        )}
      </Box>
      {chrome.borders && (
        <Text color={THEME.border} wrap="truncate-end">
          {frameWidth >= 2 ? `╰${rule}╯` : "─"}
        </Text>
      )}
    </Box>
  );
}
