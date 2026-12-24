import { SearchIcon } from "lucide-react";
import { useContext, useId, useMemo, useState } from "react";

import {
  Combobox,
  ComboboxInput,
  ComboboxItem,
  ComboboxList,
  ComboboxEmpty,
} from "#/components/ui/combobox.js";
import { Label } from "#/components/ui/label.js";
import { ModalCloseContext } from "#/lib/modal-context.js";
import { MAX_SESSION_SEARCH_CHARS } from "@/session/constants.js";
import {
  normalizeSessionSearchText,
  splitSessionSearchTerms,
} from "@/session/search.js";

interface PickerItem {
  id: string;
  label: string;
  detail?: string;
  meta?: string;
  searchText?: string;
  current?: boolean;
  onCurrentPath?: boolean;
  hasChildren?: boolean;
  folded?: boolean;
}

interface PickerListProps {
  items: PickerItem[];
  onSelect: (id: string) => void;
  onBranchToggle?: (id: string, folded: boolean) => void;
}

export function PickerList({
  items,
  onSelect,
  onBranchToggle,
}: PickerListProps) {
  const closeModal = useContext(ModalCloseContext);
  const id = useId();
  const [query, setQuery] = useState("");
  const [highlighted, setHighlighted] = useState<PickerItem>();
  const searchable = useMemo(
    () =>
      items.map((item) =>
        normalizeSessionSearchText(
          `${item.label} ${item.detail ?? ""} ${item.searchText ?? ""}`,
        ),
      ),
    [items],
  );
  const filtered = useMemo(() => {
    const terms = splitSessionSearchTerms(query);
    return terms.length
      ? items.filter((_, index) =>
          terms.every((term) => searchable[index].includes(term)),
        )
      : items;
  }, [items, query, searchable]);
  const highlightedIndex = highlighted ? filtered.indexOf(highlighted) : -1;
  const selectedIndex =
    highlightedIndex >= 0
      ? highlightedIndex
      : Math.max(
          0,
          filtered.findIndex((item) => item.current),
        );
  const selected = filtered[selectedIndex];
  return (
    <Combobox<PickerItem>
      items={items}
      filteredItems={filtered}
      inline
      open
      autoHighlight
      inputValue={query}
      onInputValueChange={setQuery}
      itemToStringLabel={(item) => item.label}
      itemToStringValue={(item) => item.id}
      onValueChange={(item) => {
        if (item) {
          onSelect(item.id);
        }
      }}
      onItemHighlighted={setHighlighted}
    >
      <div
        className="flex min-h-0 flex-1 flex-col"
        onKeyDown={(event) => {
          if (event.nativeEvent.isComposing) {
            return;
          }
          if (event.key === "Escape") {
            event.preventDefault();
            event.stopPropagation();
            closeModal();
          } else if (
            (event.key === "ArrowLeft" || event.key === "ArrowRight") &&
            selected?.hasChildren &&
            onBranchToggle
          ) {
            event.preventDefault();
            onBranchToggle(selected.id, event.key === "ArrowLeft");
          }
        }}
      >
        <div className="picker-search mx-4 my-3 flex items-center gap-2 rounded-xl border border-border bg-canvas px-3 py-1.5 focus-within:border-accent sm:mx-5">
          <Label className="sr-only" htmlFor={`${id}-search`}>
            Search:
          </Label>
          <SearchIcon className="size-4 text-muted" aria-hidden="true" />
          <ComboboxInput
            id={`${id}-search`}
            maxLength={MAX_SESSION_SEARCH_CHARS}
            autoFocus
            showTrigger={false}
            placeholder="Filter choices…"
            className="min-w-0 flex-1 border-none ring-0! dark:bg-transparent"
          />
          <span className="text-xs text-dim">
            {selected ? String(selectedIndex + 1) : "0"}/
            {String(filtered.length)}
          </span>
        </div>
        <ComboboxList
          aria-label="Choices"
          className="max-h-none min-h-0 overflow-y-auto px-2 pb-2"
        >
          {(item: PickerItem) => (
            <ComboboxItem
              key={item.id}
              value={item}
              aria-current={item.current || undefined}
              className={`flex w-full cursor-pointer items-baseline gap-2 rounded-l-none rounded-r-lg border-l-2 px-3 py-2.5 text-left data-highlighted:bg-selected ${item.onCurrentPath ? "border-l-accent/60" : "border-l-transparent"}`}
            >
              <span className="min-w-0 flex-1">
                <span
                  className={
                    onBranchToggle
                      ? "block truncate whitespace-pre"
                      : "block truncate"
                  }
                >
                  {onBranchToggle
                    ? item.label.replace(/[\r\n]+/gu, " ")
                    : item.label}
                </span>
                {item.detail && (
                  <span className="mt-0.5 block truncate text-xs text-muted">
                    {item.detail}
                  </span>
                )}
              </span>
              {item.current && (
                <span className="shrink-0 text-success" aria-label="Current">
                  ✓
                </span>
              )}
              {item.meta && (
                <span className="shrink-0 text-xs text-dim">{item.meta}</span>
              )}
            </ComboboxItem>
          )}
        </ComboboxList>
        <ComboboxEmpty className="px-3 py-2 text-muted">
          No matching entries
        </ComboboxEmpty>
        <p className="border-t border-border bg-surface px-4 py-3 text-xs text-dim sm:px-5">
          ↑↓ navigate · Enter select · Esc cancel
        </p>
      </div>
    </Combobox>
  );
}
