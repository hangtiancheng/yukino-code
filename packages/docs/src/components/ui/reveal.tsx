import type { Child } from "@yukino.js/backbone";
import { animate } from "motion";
import { EASE, onceInView, prefersReducedMotion } from "@/lib/motion";

const revealed = new WeakSet<HTMLElement>();

export function Reveal({
  className,
  children,
  delay = 0,
}: {
  className?: string;
  children?: Child;
  delay?: number;
}) {
  let stop: (() => void) | undefined;

  return (
    <div
      className={className}
      ref={(element) => {
        stop?.();
        if (!element || prefersReducedMotion() || revealed.has(element)) return;

        element.style.opacity = "0";
        element.style.transform = "translateY(22px)";
        stop = onceInView(
          element,
          () => {
            revealed.add(element);
            const animation = animate(
              element,
              { opacity: [0, 1], y: [22, 0] },
              { duration: 0.65, delay, ease: EASE },
            );
            void animation.finished.then(() => {
              element.style.transform = "none";
            });
          },
          "-70px 0px",
        );
      }}
    >
      {children}
    </div>
  );
}
