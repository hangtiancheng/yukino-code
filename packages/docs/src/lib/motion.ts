import { useSignal, useEffect, useRef } from "@yukino.js/backbone";
import { animate, inView } from "motion";
import type { AnimationOptions, DOMKeyframesDefinition } from "motion";

export const EASE = [0.22, 1, 0.36, 1] as const;

export function prefersReducedMotion(): boolean {
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}

export function animateIn(
  el: HTMLElement,
  keyframes: DOMKeyframesDefinition,
  options?: AnimationOptions,
) {
  return animate(
    el,
    keyframes,
    prefersReducedMotion() ? { duration: 0 } : options,
  );
}

export async function animateOut(
  el: HTMLElement,
  keyframes: DOMKeyframesDefinition,
  options?: AnimationOptions,
) {
  if (prefersReducedMotion()) return;
  await animate(el, keyframes, options).finished;
}

export function onceInView(
  el: HTMLElement,
  onEnter: () => void,
  margin?: string,
) {
  let done = false;
  const stop = inView(
    el,
    () => {
      if (done) return;
      done = true;
      onEnter();
      stop();
    },
    margin === undefined
      ? undefined
      : ({ margin } as Parameters<typeof inView>[2]),
  );
  return stop;
}

export function flipTo(el: HTMLElement, first: DOMRect) {
  const last = el.getBoundingClientRect();
  const dx = first.left - last.left;
  const dy = first.top - last.top;
  const sx = last.width === 0 ? 1 : first.width / last.width;
  const sy = last.height === 0 ? 1 : first.height / last.height;
  if (dx === 0 && dy === 0 && sx === 1 && sy === 1) return;
  animate(
    el,
    { x: [dx, 0], y: [dy, 0], scaleX: [sx, 1], scaleY: [sy, 1] },
    { type: "spring", stiffness: 400, damping: 32 },
  );
}

export function reveal(el: HTMLElement | null) {
  if (!el) return;
  if (prefersReducedMotion()) return;
  el.style.opacity = "0";
  const x = Number(el.dataset.revealX ?? 0);
  const y = Number(el.dataset.revealY ?? 12);
  const delay = Number(el.dataset.revealDelay ?? 0);
  let animation: ReturnType<typeof animate> | undefined;
  const stop = onceInView(el, () => {
    const keyframes: DOMKeyframesDefinition = { opacity: [0, 1] };
    if (x !== 0) keyframes.x = [x, 0];
    if (y !== 0) keyframes.y = [y, 0];
    animation = animate(el, keyframes, { duration: 0.45, delay, ease: EASE });
  });
  return () => {
    stop();
    animation?.stop();
  };
}

interface PanelTransition {
  exit: number;
  enter: number;
  exitDuration: number;
  duration: number;
  onEnter?: (element: HTMLDivElement) => () => void;
}

export function usePanel<T extends string>(
  initial: T,
  transition: PanelTransition,
) {
  const selected = useSignal(initial);
  const panel = useRef<HTMLDivElement>(null);
  const swapping = useRef(false);
  const active = selected.value;

  async function select(next: T) {
    const el = panel.current;
    if (!el || swapping.current || next === selected.value) return;
    swapping.current = true;
    await animateOut(
      el,
      { opacity: 0, y: transition.exit },
      { duration: transition.exitDuration, ease: EASE },
    );
    if (panel.current === el) selected.value = next;
  }

  useEffect(() => {
    const el = panel.current;
    if (!el || !swapping.current) return;
    swapping.current = false;
    if (prefersReducedMotion()) {
      el.style.opacity = "1";
      el.style.transform = "none";
      return;
    }
    const animation = animateIn(
      el,
      { opacity: [0, 1], y: [transition.enter, 0] },
      { duration: transition.duration, ease: EASE },
    );
    const stop = transition.onEnter?.(el);
    return () => {
      animation.stop();
      stop?.();
    };
  }, [active]);
  return { active, panel, select };
}
