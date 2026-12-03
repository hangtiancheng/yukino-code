import { View, signal } from "@yukino.js/backbone";
import { scrollInfo, springValue } from "motion";
import { cn } from "@/lib/cn";
import { t } from "@/lib/i18n";
import { icon } from "@/lib/icon";
import { icons } from "@/lib/icons";
import { animateIn, animateOut } from "@/lib/motion";
import { focusRing } from "@/lib/styles";

export class ScrollProgress extends View {
  private readonly button = signal<"hidden" | "entering" | "shown" | "leaving">(
    "hidden",
  );

  protected override init() {
    const progress = springValue<number>(0, {
      stiffness: 140,
      damping: 24,
      mass: 0.3,
    });
    const stopProgress = progress.on("change", (value) => {
      const bar = this.element.querySelector<HTMLElement>(
        "[data-progress-bar]",
      );
      if (bar) bar.style.scale = `${value} 1`;
    });
    const stopScroll = scrollInfo(({ y }) => {
      progress.set(y.progress);
      const shouldShow = window.scrollY > 800;
      if (shouldShow && this.button.value === "hidden") void this.showButton();
      if (!shouldShow && this.button.value === "shown") void this.hideButton();
    });
    this.signal.addEventListener(
      "abort",
      () => {
        stopScroll();
        stopProgress();
      },
      { once: true },
    );
  }

  private async showButton() {
    this.button.value = "entering";
    await this.owner.whenReady();
    if (this.signal.aborted) return;
    const el = this.element.querySelector<HTMLElement>("[data-back-top]");
    if (el) {
      animateIn(
        el,
        { opacity: [0, 1], y: [12, 0], scale: [0.9, 1] },
        { duration: 0.22 },
      );
    }
    this.button.value = "shown";
  }

  private async hideButton() {
    this.button.value = "leaving";
    const el = this.element.querySelector<HTMLElement>("[data-back-top]");
    if (el) {
      await animateOut(
        el,
        { opacity: 0, y: 12, scale: 0.9 },
        { duration: 0.22 },
      );
    }
    if (this.button.value === "leaving") this.button.value = "hidden";
  }

  protected override render() {
    return (
      <>
        <div
          data-progress-bar
          className="fixed inset-x-0 top-0 z-60 h-0.5 origin-left scale-x-0 bg-linear-to-r from-[#4285f4] via-[#9b72cb] to-[#d96570]"
          aria-hidden="true"
        />
        {this.button.value !== "hidden" ? (
          <button
            data-back-top
            type="button"
            onClick={() => window.scrollTo({ top: 0, behavior: "smooth" })}
            aria-label={t("common.backToTop")}
            className={cn(
              "shadow-soft hover:text-brand-600 dark:hover:text-brand-300 border-brand-950/8 fixed right-4 bottom-4 z-50 grid h-11 w-11 place-items-center rounded-full border bg-white/85 text-zinc-700 opacity-0 backdrop-blur transition-colors sm:right-6 sm:bottom-6 dark:border-white/10 dark:bg-white/6 dark:text-zinc-200",
              focusRing,
            )}
          >
            {icon(icons.arrowUp, "h-4 w-4")}
          </button>
        ) : null}
      </>
    );
  }
}
