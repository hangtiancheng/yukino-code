import { Box, Text, useInput } from "ink";
import type { DOMElement } from "ink";
import { useRef, useState } from "react";

import { PLAN_APPROVAL_OPTIONS } from "@/plan-file/constants.js";
import type { PlanChoice } from "@/remote/protocol.js";
import { ICONS, THEME } from "@/ui/constants.js";
import { SelectorFrame } from "@/ui/selector-frame.js";
import { TextField } from "@/ui/text-field.js";

interface PlanApprovalDialogProps {
  onSelect: (choice: PlanChoice, feedback?: string) => void;
}

export function PlanApprovalDialog({ onSelect }: PlanApprovalDialogProps) {
  const [cursor, setCursor] = useState(0);
  const focusRef = useRef<DOMElement>(null);
  const [editing, setEditing] = useState(false);
  const [feedback, setFeedback] = useState("");
  const [feedbackError, setFeedbackError] = useState(false);

  useInput(
    (_input, key) => {
      if (key.escape) {
        onSelect("defer");
      } else if (key.upArrow || key.downArrow) {
        const direction = key.upArrow ? -1 : 1;
        const count = PLAN_APPROVAL_OPTIONS.length;
        setCursor((current) => (current + direction + count) % count);
      } else if (key.return) {
        const { choice } = PLAN_APPROVAL_OPTIONS[cursor];
        if (choice === "feedback") {
          setEditing(true);
        } else {
          onSelect(choice);
        }
      }
    },
    { isActive: !editing },
  );

  return (
    <SelectorFrame
      focusRef={focusRef}
      hint={
        editing
          ? "Enter send · Esc keep planning"
          : "↑↓ move · Enter select · Esc keep planning"
      }
      title="Plan complete"
    >
      {editing ? (
        <Box ref={focusRef} flexDirection="column" paddingLeft={1}>
          <Text color={THEME.muted}>What should change?</Text>
          <TextField
            initialValue={feedback}
            prompt={`${ICONS.arrow} `}
            onChange={(value) => {
              setFeedback(value);
              if (value.trim()) {
                setFeedbackError(false);
              }
            }}
            onSubmit={(value) => {
              if (value.trim()) {
                onSelect("feedback", value.trim());
              } else {
                setFeedbackError(true);
              }
            }}
            onEscape={() => {
              onSelect("defer");
            }}
            onBoundary={(direction) => {
              if (direction === -1) {
                setEditing(false);
              }
            }}
          />
          {feedbackError && (
            <Text color={THEME.error}>Enter feedback to send it.</Text>
          )}
        </Box>
      ) : (
        PLAN_APPROVAL_OPTIONS.map(({ choice, label }, index) => {
          const selected = index === cursor;
          return (
            <Box
              key={choice}
              ref={selected ? focusRef : undefined}
              backgroundColor={selected ? THEME.selectedBg : undefined}
              paddingX={1}
              width="100%"
            >
              <Text
                color={selected ? THEME.accent : THEME.text}
                wrap="truncate-end"
              >
                {selected ? `${ICONS.arrow} ` : "  "}
                {label}
              </Text>
            </Box>
          );
        })
      )}
    </SelectorFrame>
  );
}
