import { useState } from "react";

import { Markdown } from "#/components/markdown.js";
import {
  Collapsible,
  CollapsibleTrigger,
  CollapsibleContent,
} from "#/components/ui/collapsible.js";
import { withoutInternalBlocks, hasMessageText } from "@/utils/chat-display.js";

interface ThinkingBlockProps {
  text: string;
  label: string;
  streaming?: boolean;
}

export function ThinkingBlock({
  text: raw,
  label,
  streaming = false,
}: ThinkingBlockProps) {
  const [open, setOpen] = useState(false);
  const text = withoutInternalBlocks(raw, streaming);
  if (!hasMessageText(text)) {
    return null;
  }
  return (
    <Collapsible
      open={open}
      onOpenChange={setOpen}
      className="my-3 border-l-2 border-border pl-3 text-xs leading-relaxed text-thinking"
    >
      <CollapsibleTrigger className="w-fit cursor-pointer hover:text-accent">
        {label}
        {streaming && (
          <span className="ml-1 animate-blink text-accent not-italic">▎</span>
        )}
      </CollapsibleTrigger>
      <CollapsibleContent>
        <Markdown className="mt-2" text={text} />
      </CollapsibleContent>
    </Collapsible>
  );
}
