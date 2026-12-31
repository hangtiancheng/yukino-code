import { CircleAlertIcon } from "lucide-react";
export function ErrorMessage({ content }: { content: string }) {
  return (
    <div
      role="alert"
      className="my-3 flex items-start gap-2 rounded-xl border border-error/30 bg-error-bg px-4 py-3 whitespace-pre-wrap text-error sm:px-5"
    >
      <CircleAlertIcon aria-hidden="true" className="mt-1 size-4 shrink-0" />
      {content}
    </div>
  );
}
