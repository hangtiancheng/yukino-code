import { InfoIcon } from "lucide-react";

import { Markdown } from "#/components/markdown.js";

interface SystemMessageProps {
  content: string;
  markdown?: boolean;
}

export function SystemMessage({ content, markdown }: SystemMessageProps) {
  if (markdown) {
    return (
      <Markdown
        className="my-4 rounded-2xl border border-border/70 bg-panel p-4 sm:p-5"
        text={content}
      />
    );
  }
  return (
    <div className="my-2 flex items-start gap-2.5 rounded-xl bg-surface/80 px-3.5 py-2.5 text-[13px] leading-relaxed whitespace-pre-wrap text-muted">
      <InfoIcon
        className="mt-0.5 size-4 shrink-0 text-accent"
        aria-hidden="true"
      />
      {content}
    </div>
  );
}
