import type { ScrollEvent, ScrollViewInstance } from "react-native";

interface List {
  getNativeScrollRef():
    Pick<ScrollViewInstance, "scrollToEnd"> | null | undefined;
}

export function transcriptScroll(showJump: (visible: boolean) => void) {
  let list: List | null = null;
  let interacting = false;
  let following = true;
  let frame: number | undefined;
  let away = false;

  function cancel() {
    if (frame !== undefined) cancelAnimationFrame(frame);
    frame = undefined;
  }

  function layout() {
    if (!following || frame !== undefined) return;
    frame = requestAnimationFrame(() => {
      frame = undefined;
      // FlatList estimates unmeasured rows. Use the native view's actual content height.
      list?.getNativeScrollRef()?.scrollToEnd({ animated: false });
    });
  }

  function begin() {
    interacting = true;
    following = false;
    cancel();
  }

  function position({ nativeEvent: e }: ScrollEvent) {
    const distance =
      e.contentSize.height +
      e.contentInset.bottom -
      e.layoutMeasurement.height -
      e.contentOffset.y;
    const next = distance > 24;
    if (next !== away) {
      away = next;
      showJump(away);
      if (!away && !interacting) following = true;
    }
  }

  function jump() {
    interacting = false;
    following = true;
    layout();
  }

  function end(event: ScrollEvent) {
    interacting = false;
    position(event);
    if (!away) jump();
  }

  return {
    ref: (view: List | null) => {
      list = view;
    },
    jump,
    cancel,
    handlers: {
      onContentSizeChange: layout,
      onLayout: layout,
      onScroll: position,
      onScrollBeginDrag: begin,
      onScrollEndDrag: end,
      onMomentumScrollBegin: begin,
      onMomentumScrollEnd: end,
      onScrollToTop(event: ScrollEvent) {
        begin();
        end(event);
      },
    },
  };
}
