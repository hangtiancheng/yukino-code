import type { ScrollEvent } from "react-native";
import { afterEach, expect, it, vi } from "vitest";
import { transcriptScroll } from "~/lib/transcript-scroll";

function setup() {
  vi.useFakeTimers();
  vi.stubGlobal("requestAnimationFrame", (fn: () => void) =>
    setTimeout(fn, 16),
  );
  vi.stubGlobal("cancelAnimationFrame", clearTimeout);
  const show = vi.fn();
  const scrollToEnd = vi.fn();
  const controller = transcriptScroll(show);
  controller.ref({ getNativeScrollRef: () => ({ scrollToEnd }) });
  return { ...controller, show, scrollToEnd };
}

function position(y: number, bottom = 0) {
  return {
    nativeEvent: {
      contentSize: { height: 1000 },
      layoutMeasurement: { height: 400 },
      contentInset: { bottom },
      contentOffset: { y },
    },
  } as ScrollEvent;
}

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

it("follows streaming content and keyboard resizing despite intermediate scroll events", () => {
  const { handlers, scrollToEnd } = setup();
  handlers.onLayout();
  handlers.onScroll(position(350));
  handlers.onContentSizeChange();
  vi.advanceTimersByTime(16);
  expect(scrollToEnd).toHaveBeenCalledExactlyOnceWith({ animated: false });
  handlers.onLayout();
  vi.advanceTimersByTime(16);
  expect(scrollToEnd).toHaveBeenCalledTimes(2);
});

it("pauses while reading, including during momentum, and resumes on jump", () => {
  const { handlers, jump, scrollToEnd, show } = setup();
  handlers.onContentSizeChange();
  handlers.onScrollBeginDrag();
  handlers.onScrollEndDrag(position(595));
  handlers.onMomentumScrollBegin();
  handlers.onScroll(position(300));
  handlers.onMomentumScrollEnd(position(100));
  handlers.onContentSizeChange();
  vi.advanceTimersByTime(32);
  expect(show).toHaveBeenCalledExactlyOnceWith(true);
  expect(scrollToEnd).not.toHaveBeenCalled();
  jump();
  vi.advanceTimersByTime(16);
  expect(scrollToEnd).toHaveBeenCalledOnce();
  handlers.onScroll(position(600));
  expect(show).toHaveBeenLastCalledWith(false);
});

it("accounts for the bottom inset and resumes after a manual return", () => {
  const { handlers, scrollToEnd, show, cancel } = setup();
  handlers.onScrollToTop(position(0));
  handlers.onScrollBeginDrag();
  handlers.onScrollEndDrag(position(600, 34));
  expect(show).toHaveBeenLastCalledWith(true);
  handlers.onContentSizeChange();
  vi.advanceTimersByTime(16);
  expect(scrollToEnd).not.toHaveBeenCalled();
  handlers.onScrollBeginDrag();
  handlers.onScrollEndDrag(position(635, 34));
  expect(show).toHaveBeenLastCalledWith(false);
  vi.advanceTimersByTime(16);
  handlers.onContentSizeChange();
  cancel();
  vi.advanceTimersByTime(16);
  expect(scrollToEnd).toHaveBeenCalledOnce();
});
