import { lazy, Suspense } from "react";

const MarkdownOutput = lazy(() => import("./markdown-output"));

export function Markdown({
  text,
  streaming = false,
}: {
  text: string;
  streaming?: boolean;
}) {
  return (
    <Suspense
      fallback={<div className="chat-markdown whitespace-pre-wrap">{text}</div>}
    >
      <MarkdownOutput text={text} streaming={streaming} />
    </Suspense>
  );
}
