import { useRef, useEffect, type Child } from "@yukino.js/backbone";
import { animate } from "motion";
import { EASE, onceInView, prefersReducedMotion } from "@/lib/motion";

export function Reveal({
  className,
  children,
  delay = 0,
}: {
  className?: string;
  children?: Child;
  delay?: number;
}) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = ref.current!;
    if (prefersReducedMotion()) return;
    el.style.opacity = "0";
    el.style.transform = "translateY(22px)";
    let animation: ReturnType<typeof animate> | undefined;
    const stop = onceInView(
      el,
      () => {
        animation = animate(
          el,
          { opacity: [0, 1], y: [22, 0] },
          { duration: 0.65, delay, ease: EASE },
        );
        void animation.finished.then(() => {
          el.style.transform = "none";
        });
      },
      "-70px 0px",
    );
    return () => {
      stop();
      animation?.stop();
    };
  }, [delay]);
  return (
    <div className={className} ref={ref}>
      {children}
    </div>
  );
}
