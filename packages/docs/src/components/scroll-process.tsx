import { Button } from "@/components/ui/button";
import { ArrowUp } from "lucide-react";
import { useTranslation } from "react-i18next";

export function ScrollProgress() {
  const { t } = useTranslation();
  return (
    <>
      <div
        data-progress-bar
        className="fixed inset-x-0 top-0 z-60 h-0.5 origin-left scale-x-0 bg-linear-to-r from-[#4285f4] via-[#9b72cb] to-[#d96570]"
        aria-hidden="true"
      />

      <Button
        variant="ghost"
        size="icon"
        hidden
        data-back-top
        type="button"
        aria-label={t("common.backToTop")}
        className="fixed right-4 bottom-4 z-50 grid size-11 place-items-center rounded-full border border-brand-950/8 bg-white/85 text-zinc-700 shadow-soft backdrop-blur transition-colors hover:text-brand-600 sm:right-6 sm:bottom-6 dark:border-white/10 dark:bg-white/6 dark:text-zinc-200 dark:hover:text-brand-300"
      >
        <ArrowUp aria-hidden="true" className="size-4" />
      </Button>
    </>
  );
}
