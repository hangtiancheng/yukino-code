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
import { useTranslation } from "react-i18next";
import { toast } from "sonner";

export function PlanDialog({
  plan,
}: {
  plan: { id: string; content: string };
}): React.JSX.Element {
  const { t } = useTranslation();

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
        <DialogTitle>{t("plan.execute")}</DialogTitle>
        <DialogDescription>{t("plan.notice")}</DialogDescription>
        <div className="min-h-0 overflow-auto rounded-lg border p-4">
          <Markdown text={plan.content} />
        </div>
        <Textarea
          value={feedback}
          onChange={(event) => {
            setFeedback(event.target.value);
          }}
          placeholder={t("plan.feedback")}
          aria-label={t("plan.planFeedback")}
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
            {t("common.cancel")}
          </Button>
          <Button
            variant="outline"
            disabled={busy || !feedback.trim()}
            onClick={() => {
              respond("feedback");
            }}
          >
            {t("plan.revise")}
          </Button>
          <Button
            disabled={busy}
            onClick={() => {
              respond("approve");
            }}
          >
            {t("plan.approve")}
          </Button>
        </div>
      </DialogContent>
    </Dialog>
  );
}
