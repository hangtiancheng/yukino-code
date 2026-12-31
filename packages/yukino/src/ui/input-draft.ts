import { useCallback, useLayoutEffect, useMemo, useRef, useState } from "react";
import type { SetStateAction } from "react";

import type { PasteStore } from "@/ui/input-paste.js";
import { editText, type TextEditAction } from "@/ui/text-edit.js";

interface InputPosition {
  lines: string[];
  cursorLine: number;
  cursorCol: number;
  pastes?: PasteStore;
}

export interface InputDraft extends InputPosition {
  historyIndex: number;
  historyDraft: InputPosition | null;
}

export function useInputDraft(
  draftRef?: { current: InputDraft | null },
  onChange?: (value: string) => void,
) {
  const [draft, setDraft] = useState<InputDraft>(() => {
    const saved = draftRef?.current;
    return saved
      ? {
          ...saved,
          lines: [...saved.lines],
          historyDraft: saved.historyDraft
            ? { ...saved.historyDraft, lines: [...saved.historyDraft.lines] }
            : null,
        }
      : {
          lines: [""],
          cursorLine: 0,
          cursorCol: 0,
          historyIndex: -1,
          historyDraft: null,
        };
  });
  const latest = useRef(draft);

  useLayoutEffect(() => {
    if (draftRef) {
      draftRef.current = latest.current;
    }
  }, [draftRef]);

  const commit = useCallback(
    (next: InputDraft) => {
      const previous = latest.current;
      latest.current = next;
      // Persist before scheduling React: a selector can unmount the editor in
      // the same event, before a render or effect has a chance to save it.
      if (draftRef) {
        draftRef.current = next;
      }
      setDraft(next);
      if (next.lines !== previous.lines) {
        onChange?.(next.lines.join("\n"));
      }
    },
    [draftRef, onChange],
  );

  const update = useCallback(
    <Field extends keyof InputDraft>(
      field: Field,
      value: SetStateAction<InputDraft[Field]>,
    ) => {
      const previous = latest.current;
      const next = {
        ...previous,
        [field]: typeof value === "function" ? value(previous[field]) : value,
      };
      if (field === "pastes" && next.pastes === undefined) {
        delete next.pastes;
      }
      if (previous[field] !== next[field]) {
        commit(next);
      }
    },
    [commit],
  );

  const setters = useMemo(
    () => ({
      getDraft: () => latest.current,
      applyEdit: (action: TextEditAction) => {
        const current = latest.current;
        const next = editText(current, action, current.pastes);
        commit({ ...current, ...next });
      },
      setLines: (value: SetStateAction<string[]>) => {
        update("lines", value);
      },
      setCursorLine: (value: SetStateAction<number>) => {
        update("cursorLine", value);
      },
      setCursorCol: (value: SetStateAction<number>) => {
        update("cursorCol", value);
      },
      setHistoryIndex: (value: SetStateAction<number>) => {
        update("historyIndex", value);
      },
      setHistoryDraft: (value: InputPosition | null) => {
        update("historyDraft", value);
      },
      setPastes: (value: PasteStore | undefined) => {
        update("pastes", value);
      },
    }),
    [commit, update],
  );

  return { ...draft, ...setters };
}
