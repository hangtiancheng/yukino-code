import { Button } from "@/components/ui/button";
import { Check, Copy } from "lucide-react";
import { cn } from "cn";
import { useTranslation } from "react-i18next";

export function CopyButton({
  value,
  label,
  buttonClass,
}: {
  value: string;
  label?: string;
  buttonClass?: string;
}) {
  const { t } = useTranslation();
  return (
    <Button
      variant="ghost"
      size="icon"
      type="button"
      data-copy={value}
      data-copied-label={t("common.copied")}
      aria-label={label || t("common.copy")}
      className={cn(
        "group rounded-lg text-zinc-500 hover:bg-brand-500/10 hover:text-brand-950 dark:text-zinc-400 dark:hover:bg-white/10 dark:hover:text-white no-js:hidden",
        buttonClass,
      )}
    >
      <Check
        aria-hidden="true"
        className="hidden size-4 text-accent-600 group-data-copied:block"
      />
      <Copy
        aria-hidden="true"
        className="size-4 transition-transform group-hover:scale-105 group-data-copied:hidden"
      />
    </Button>
  );
}

export function CommandBar({
  command,
  leading,
  className,
}: {
  command: string;
  leading?: string;
  className?: string;
}) {
  return (
    <div
      className={cn(
        "flex items-center gap-2 rounded-2xl border border-brand-950/10 bg-white/85 p-1.5 pl-2 shadow-soft backdrop-blur dark:border-white/10 dark:bg-white/4 dark:shadow-none",
        className,
      )}
    >
      {leading ? (
        <span className="hidden shrink-0 items-center rounded-xl bg-brand-700 px-3.5 py-2 text-xs font-semibold text-white sm:inline-flex dark:bg-brand-300 dark:text-brand-950">
          {leading}
        </span>
      ) : null}
      <code className="flex-1 truncate px-1 font-mono text-[13px] text-zinc-700 dark:text-zinc-300">
        {command}
      </code>
      <CopyButton value={command} />
    </div>
  );
}
