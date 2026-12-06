import { z } from "zod";

import {
  SEARCH_TRANSCRIPTS_TOOL,
  TRANSCRIPT_SEARCH_CONTEXT_CHARS,
  TRANSCRIPT_SEARCH_MATCHES,
  TRANSCRIPT_SEARCH_MAX_QUERY_CHARS,
} from "@/memory/constants.js";
import { SEARCH_TRANSCRIPTS_DESCRIPTION } from "@/memory/prompts.js";
import { loadSessionEntries } from "@/session/index.js";
import type { ToolCategory, ToolContext, ToolResult } from "@/tools/types.js";
import { ValidatedTool } from "@/tools/validated-tool.js";
import { contentToText } from "@/utils/index.js";

const SearchTranscriptInput = z.strictObject({
  session_id: z.string(),
  query: z.string().trim().min(1).max(TRANSCRIPT_SEARCH_MAX_QUERY_CHARS),
});

export class SearchTranscriptsTool extends ValidatedTool<
  z.output<typeof SearchTranscriptInput>
> {
  name = SEARCH_TRANSCRIPTS_TOOL;
  description = SEARCH_TRANSCRIPTS_DESCRIPTION;
  category: ToolCategory = "read";

  constructor(
    private cwd: string,
    private sessionIds: ReadonlySet<string>,
  ) {
    super();
  }

  parameters() {
    return SearchTranscriptInput;
  }

  protected executeValidated(
    context: ToolContext,
    { session_id, query }: z.output<typeof SearchTranscriptInput>,
  ): Promise<ToolResult> {
    if (!this.sessionIds.has(session_id)) {
      return Promise.resolve({
        output: "Session is outside the consolidation scope.",
        isError: true,
      });
    }
    context.abortSignal?.throwIfAborted();
    const search = query.toLowerCase();
    const matches = [];
    for (const { entryId, message } of loadSessionEntries(
      this.cwd,
      session_id,
    )) {
      if (message.role === "system") {
        continue;
      }
      const texts = [
        contentToText(message.content),
        ...(message.tool_results?.map((result) => result.content) ?? []),
      ];
      for (const text of texts) {
        const match = text.toLowerCase().indexOf(search);
        if (match >= 0) {
          matches.push({
            entryId,
            role: message.role,
            excerpt: text.slice(
              Math.max(0, match - TRANSCRIPT_SEARCH_CONTEXT_CHARS),
              match + query.length + TRANSCRIPT_SEARCH_CONTEXT_CHARS,
            ),
          });
        }
        if (matches.length >= TRANSCRIPT_SEARCH_MATCHES) {
          return Promise.resolve({
            output: JSON.stringify(matches),
            isError: false,
          });
        }
      }
    }
    return Promise.resolve({ output: JSON.stringify(matches), isError: false });
  }
}
