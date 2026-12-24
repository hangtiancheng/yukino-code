import { useComputed, useSignal, useEffect, useRef } from "@yukino.js/backbone";
import { cn } from "@/lib/cn";
import { t } from "@/lib/i18n";
import { icon } from "@/lib/icon";
import { icons } from "@/lib/icons";
import { focusRing } from "@/lib/styles";

export function CopyButton({
  value,
  label,
  buttonClass,
}: {
  value: string;
  label?: string;
  buttonClass?: string;
}) {
  const copied = useSignal(false);
  const timer = useRef<number | undefined>(undefined);
  const button = useRef<HTMLButtonElement>(null);
  useEffect(() => () => window.clearTimeout(timer.current), []);
  async function copy() {
    try {
      await navigator.clipboard.writeText(value);
      if (!button.current) return;
      copied.value = true;
      window.clearTimeout(timer.current);
      timer.current = window.setTimeout(() => {
        copied.value = false;
      }, 1900);
    } catch {
      copied.value = false;
    }
  }

  return (
    <button
      type="button"
      ref={button}
      onClick={() => void copy()}
      aria-label={useComputed(
        () => (copied.value ? t("common.copied") : label || t("common.copy")),
        [label],
      )}
      className={cn(
        "group inline-flex h-9 w-9 shrink-0 items-center justify-center rounded-lg text-zinc-500 transition-colors hover:bg-brand-500/10 hover:text-brand-950 dark:text-zinc-400 dark:hover:bg-white/10 dark:hover:text-white",
        focusRing,
        buttonClass,
      )}
    >
      {useComputed(
        () =>
          copied.value
            ? icon(icons.check, "h-4 w-4 text-accent-600")
            : icon(
                icons.copy,
                "h-4 w-4 transition-transform group-hover:scale-105",
              ),
        [],
      )}
    </button>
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
