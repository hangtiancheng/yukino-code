import { useComputed, useEffect, useRef } from "@yukino.js/backbone";
import { scrollInfo, springValue } from "motion";
import { cn } from "@/lib/cn";
import { t } from "@/lib/i18n";
import { icon } from "@/lib/icon";
import { icons } from "@/lib/icons";
import { animateIn } from "@/lib/motion";
import { focusRing } from "@/lib/styles";

export function ScrollProgress() {
  const bar = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const el = button.current!;
    const progress = springValue<number>(0, {
      stiffness: 140,
      damping: 24,
      mass: 0.3,
    });
    const stopProgress = progress.on("change", (value) => {
      if (bar.current) bar.current.style.scale = String(value) + " 1";
    });
    let shown = false;
    let animation: ReturnType<typeof animateIn> | undefined;
    const stopScroll = scrollInfo(({ y }) => {
      progress.set(y.progress);
      const visible = window.scrollY > 800;
      if (visible === shown) return;
      shown = visible;
      animation?.stop();
      el.hidden = false;
      animation = animateIn(
        el,
        visible
          ? { opacity: [0, 1], y: [12, 0], scale: [0.9, 1] }
          : { opacity: 0, y: 12, scale: 0.9 },
        { duration: 0.22 },
      );
      if (!visible)
        void animation.finished.then(() => {
          if (!shown) el.hidden = true;
        });
    });
    return () => {
      stopScroll();
      stopProgress();
      progress.destroy();
      animation?.stop();
    };
  }, []);
  return (
    <>
      <div
        ref={bar}
        data-progress-bar
        className="fixed inset-x-0 top-0 z-60 h-0.5 origin-left scale-x-0 bg-linear-to-r from-[#4285f4] via-[#9b72cb] to-[#d96570]"
        aria-hidden="true"
      />

      <button
        ref={button}
        hidden
        data-back-top
        type="button"
        onClick={() => window.scrollTo({ top: 0, behavior: "smooth" })}
        aria-label={useComputed(() => t("common.backToTop"), [])}
        className={cn(
          "fixed right-4 bottom-4 z-50 grid h-11 w-11 place-items-center rounded-full border border-brand-950/8 bg-white/85 text-zinc-700 opacity-0 shadow-soft backdrop-blur transition-colors hover:text-brand-600 sm:right-6 sm:bottom-6 dark:border-white/10 dark:bg-white/6 dark:text-zinc-200 dark:hover:text-brand-300",
          focusRing,
        )}
      >
        {icon(icons.arrowUp, "h-4 w-4")}
      </button>
    </>
  );
}
