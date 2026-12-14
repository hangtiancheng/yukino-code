import { useEffect, useRef } from "react";

import { formatAtMention } from "@/conversation/mention.js";
import { relativePathWithin } from "@/utils/paths.js";
import { connectToIde, type IdeConnection } from "@/vscode/ide-client.js";

export function useIdeInput(cwd: string) {
  const insertInputTextRef = useRef<((text: string) => void) | null>(null);
  const clearInputRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    let connection: IdeConnection | null = null;
    let cancelled = false;
    const controller = new AbortController();
    void connectToIde({
      cwd: cwd,
      signal: controller.signal,
      onAtMentioned: ({ filePath, lineStart, lineEnd }) => {
        const shown = relativePathWithin(cwd, filePath) || filePath;
        let range = "";
        if (lineStart !== undefined) {
          range += `#L${String(lineStart)}`;
          if (lineEnd !== undefined && lineEnd !== lineStart) {
            range += `-${String(lineEnd)}`;
          }
        }
        insertInputTextRef.current?.(formatAtMention(shown, range) + " ");
      },
    }).then((connected) => {
      if (!connected) {
        return;
      }
      if (cancelled) {
        void connected.close();
        return;
      }
      connection = connected;
    });
    return () => {
      cancelled = true;
      controller.abort();
      void connection?.close();
    };
  }, [cwd]);

  return { insertInputTextRef, clearInputRef };
}
