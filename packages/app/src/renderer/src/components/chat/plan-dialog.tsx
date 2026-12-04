import { Markdown } from "@renderer/components/chat/markdown";
import { Button } from "@renderer/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogTitle,
} from "@renderer/components/ui/dialog";
import { Textarea } from "@renderer/components/ui/textarea";
import { useState } from "react";
import { toast } from "sonner";

export function PlanDialog({
  plan,
}: {
  plan: { id: string; content: string };
}): React.JSX.Element {
  const [feedback, setFeedback] = useState("");
  const [busy, setBusy] = useState(false);
  const respond = (choice: "approve" | "feedback"): void => {
    setBusy(true);
    void window.electronApi
      .respondPlan(plan.id, choice, feedback)
      .catch((error: unknown) => toast.error(String(error)))
      .finally(() => {
        setBusy(false);
      });
  };
  return (
    <Dialog open>
      <DialogContent
        className="flex max-h-[85vh] flex-col sm:max-w-2xl"
        showCloseButton={false}
      >
        <DialogTitle>Execute plan</DialogTitle>
        <DialogDescription>
          Tool permissions are still required during execution.
        </DialogDescription>
        <div className="min-h-0 overflow-auto rounded-lg border p-4">
          <Markdown text={plan.content} />
        </div>
        <Textarea
          value={feedback}
          onChange={(event) => {
            setFeedback(event.target.value);
          }}
          placeholder="Feedback"
          aria-label="Plan feedback"
        />
        <div className="flex flex-wrap justify-end gap-2">
          <Button
            variant="ghost"
            disabled={busy}
            onClick={() => {
              void window.electronApi
                .abort()
                .catch((error: unknown) => toast.error(String(error)));
            }}
          >
            Cancel
          </Button>
          <Button
            variant="outline"
            disabled={busy || !feedback.trim()}
            onClick={() => {
              respond("feedback");
            }}
          >
            Revise plan
          </Button>
          <Button
            disabled={busy}
            onClick={() => {
              respond("approve");
            }}
          >
            Approve and run
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
