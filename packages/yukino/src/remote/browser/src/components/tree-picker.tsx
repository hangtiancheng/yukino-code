import { useMemo } from "react";

import { Modal, ModalHeader } from "#/components/modal.js";
import { PickerList } from "#/components/picker-list.js";
import { Button } from "#/components/ui/button.js";
import type { SessionTreeRow } from "#/types.js";
import { sessionTreeLabel } from "@/session/tree-label.js";

export function TreePicker({
  rows,
  onPick,
  onClose,
  onControl,
}: {
  rows: SessionTreeRow[];
  onControl: (command: string) => void;
  onPick: (id: string) => void;
  onClose: () => void;
}) {
  const items = useMemo(
    () =>
      rows.map((row) => ({
        ...row,
        label: sessionTreeLabel(row),
        meta: row.folded ? "folded" : undefined,
      })),
    [rows],
  );
  return (
    <Modal label="Session tree" onEscape={onClose}>
      <ModalHeader
        title="Session tree"
        subtitle="Search text, label or role:user. Navigation does not rewind files or restart tasks."
      />
      <div className="grid grid-cols-2 gap-1 border-b border-border px-4 py-2 sm:flex sm:px-5 [&_button]:min-h-9 [&_button]:cursor-pointer [&_button]:px-2 [&_button]:text-xs [&_button]:text-muted [&_button:hover]:bg-selected [&_button:hover]:text-bright">
        <Button
          type="button"
          onClick={() => {
            onControl("fold --all");
          }}
        >
          Fold branches
        </Button>
        <Button
          type="button"
          onClick={() => {
            onControl("unfold --all");
          }}
        >
          Unfold branches
        </Button>
        <Button
          type="button"
          onClick={() => {
            onControl("--labeled-only");
          }}
        >
          Labeled only
        </Button>
        <Button
          type="button"
          onClick={() => {
            onControl("--all-labels");
          }}
        >
          All entries
        </Button>
      </div>
      <PickerList
        items={items}
        onSelect={onPick}
        onBranchToggle={(id, folded) => {
          onControl(`${folded ? "fold" : "unfold"} ${id}`);
        }}
      />
    </Modal>
  );
}
