import { useState } from "react";

import { Markdown } from "#/components/markdown.js";
import { Modal, ModalHeader } from "#/components/modal.js";
import { Button } from "#/components/ui/button.js";
import { Textarea } from "#/components/ui/textarea.js";
import type { PlanApprovalPayload, PlanChoice } from "#/types.js";
import { PLAN_APPROVAL_OPTIONS } from "@/plan-file/constants.js";

interface PlanApprovalDialogProps {
  request: PlanApprovalPayload;
  connected: boolean;
  onChoose: (choice: PlanChoice, feedback?: string) => void;
}

export function PlanApprovalDialog({
  request,
  connected,
  onChoose,
}: PlanApprovalDialogProps) {
  const [feedback, setFeedback] = useState("");
  const [feedbackOpen, setFeedbackOpen] = useState(false);

  return (
    <Modal
      label="Plan approval"
      maxWidth="max-w-2xl"
      onEscape={
        connected
          ? () => {
              onChoose("defer");
            }
          : undefined
      }
    >
      <ModalHeader title="Plan complete" />

      <div className="min-h-0 flex-1 overflow-y-auto px-4 py-4 sm:px-5">
        {request.planPath && (
          <p className="mb-3 font-mono text-xs text-muted">
            {request.planPath}
          </p>
        )}
        {request.planContent ? (
          <Markdown text={request.planContent} />
        ) : (
          <p className="text-sm text-muted">The plan file is empty.</p>
        )}
      </div>

      <div className="max-h-[60dvh] shrink-0 overflow-y-auto border-t border-border px-4 py-3 sm:px-5">
        {!connected && (
          <p className="mb-2 text-sm text-warning">
            Waiting for the connection…
          </p>
        )}
        {feedbackOpen ? (
          <form
            onSubmit={(event) => {
              event.preventDefault();
              if (connected && feedback.trim()) {
                onChoose("feedback", feedback.trim());
              }
            }}
          >
            <Textarea
              value={feedback}
              autoFocus
              onChange={(event) => {
                setFeedback(event.target.value);
              }}
              placeholder="What should change?"
              aria-label="Plan feedback"
              rows={2}
              className="mb-3 w-full resize-y bg-bg"
            />
            <div className="flex justify-end gap-2">
              <Button
                type="button"
                variant="ghost"
                size="lg"
                onClick={() => {
                  setFeedbackOpen(false);
                }}
              >
                Back
              </Button>
              <Button
                type="submit"
                variant="default"
                size="lg"
                disabled={!connected || !feedback.trim()}
              >
                Send feedback
              </Button>
            </div>
          </form>
        ) : (
          <div className="grid gap-2 sm:grid-cols-2">
            {PLAN_APPROVAL_OPTIONS.map(({ choice, label }) => (
              <Button
                key={choice}
                type="button"
                variant={choice === "manual" ? "default" : "outline"}
                disabled={!connected}
                className={`min-h-10 px-3 py-1.5 whitespace-normal ${choice === "yolo" ? "text-warning hover:text-warning" : ""}`}
                onClick={() => {
                  if (choice === "feedback") {
                    setFeedbackOpen(true);
                  } else {
                    onChoose(choice);
                  }
                }}
              >
                {label}
              </Button>
            ))}
          </div>
        )}
      </div>
    </Modal>
  );
}
