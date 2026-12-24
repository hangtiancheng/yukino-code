import { Badge } from "@renderer/components/ui/badge";
import { Button } from "@renderer/components/ui/button";
import { Card, CardContent } from "@renderer/components/ui/card";
import { Input } from "@renderer/components/ui/input";
import { Label } from "@renderer/components/ui/label";
import { Separator } from "@renderer/components/ui/separator";
import {
  ToggleGroup,
  ToggleGroupItem,
} from "@renderer/components/ui/toggle-group";
import type { ChatItem } from "@renderer/lib/chat-state";
import { CircleHelpIcon } from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";

type AskItem = Extract<ChatItem, { kind: "ask" }>;

const OTHER = "__other__";

interface QuestionDraft {
  selected: string[];
  otherText: string;
}

export function AskCard({
  item,
  onRespond,
}: {
  item: AskItem;
  onRespond: (id: string, answers: Record<string, string>) => void;
}): React.JSX.Element {
  const { t } = useTranslation();

  const [drafts, setDrafts] = useState<QuestionDraft[]>(() =>
    item.payload.questions.map(({ options, allowCustomAnswer }) => ({
      selected: allowCustomAnswer && !options.length ? [OTHER] : [],
      otherText: "",
    })),
  );

  const answers = Object.fromEntries(
    item.payload.questions.map((question, index) => {
      const draft = drafts[index];
      const parts = draft.selected
        .filter((value) => value !== OTHER)
        .map((value) => question.options[Number(value)].label);
      if (
        question.allowCustomAnswer &&
        draft.selected.includes(OTHER) &&
        draft.otherText.trim()
      ) {
        parts.push(draft.otherText.trim());
      }
      return [question.question, parts.join(", ")];
    }),
  );
  const complete = item.payload.questions.every(
    ({ question }) => answers[question].trim() !== "",
  );

  const setSelected = (questionIndex: number, selected: string[]): void => {
    setDrafts((previous) =>
      previous.map((draft, index) =>
        index === questionIndex ? { ...draft, selected } : draft,
      ),
    );
  };

  const setOtherText = (questionIndex: number, otherText: string): void => {
    setDrafts((previous) =>
      previous.map((draft, index) =>
        index === questionIndex ? { ...draft, otherText } : draft,
      ),
    );
  };

  return (
    <Card className="w-full max-w-2xl gap-0 rounded-2xl bg-surface py-0 ring-border/75">
      <CardContent className="flex flex-col gap-4 p-4">
        <div className="flex flex-wrap items-center gap-2">
          <span className="flex size-8 shrink-0 items-center justify-center rounded-lg bg-accent text-accent-foreground">
            <CircleHelpIcon className="size-4" />
          </span>
          <span className="text-sm font-medium">{t("ask.question")}</span>
          {item.answered ? (
            <Badge variant="secondary" className="text-[10px]">
              {t("ask.answered")}
            </Badge>
          ) : (
            <Badge variant="outline" className="text-[10px]">
              {t("ask.needsInput")}
            </Badge>
          )}
        </div>

        {item.payload.questions.map((question, questionIndex) => {
          const draft = drafts[questionIndex];
          const last = questionIndex === item.payload.questions.length - 1;
          return (
            <div key={question.question} className="flex flex-col gap-3">
              <div className="flex flex-col gap-1">
                <p className="text-sm leading-relaxed font-medium wrap-anywhere whitespace-pre-line">
                  {question.question}
                </p>
                {question.multiSelect ? (
                  <span className="text-xs text-muted-foreground">
                    {t("ask.select")}
                  </span>
                ) : null}
              </div>

              {question.options.length > 0 && (
                <ToggleGroup
                  multiple={question.multiSelect}
                  orientation="vertical"
                  className="w-full"
                  value={draft.selected}
                  onValueChange={(value) => {
                    setSelected(questionIndex, value);
                  }}
                  disabled={item.answered}
                >
                  {question.options.map((option, index) => (
                    <ToggleGroupItem
                      key={option.label}
                      value={String(index)}
                      variant="outline"
                      className="h-auto min-h-9 w-full min-w-0 justify-start whitespace-normal"
                    >
                      <span className="flex min-w-0 flex-col items-start gap-1 py-1.5 text-left wrap-anywhere">
                        <span className="text-sm font-medium">
                          {option.label}
                        </span>
                        {option.description ? (
                          <span className="text-xs leading-relaxed text-muted-foreground">
                            {option.description}
                          </span>
                        ) : null}
                      </span>
                    </ToggleGroupItem>
                  ))}
                  {question.allowCustomAnswer && (
                    <ToggleGroupItem
                      value={OTHER}
                      variant="outline"
                      className="w-full justify-start"
                    >
                      <span className="text-sm font-medium">
                        {t("ask.customPlaceholder")}
                      </span>
                    </ToggleGroupItem>
                  )}
                </ToggleGroup>
              )}

              {question.allowCustomAnswer && draft.selected.includes(OTHER) ? (
                <div className="flex flex-col gap-1.5">
                  <Label
                    htmlFor={`${item.id}-${questionIndex}-other`}
                    className="sr-only"
                  >
                    {t("ask.custom")}
                  </Label>
                  <Input
                    id={`${item.id}-${questionIndex}-other`}
                    autoFocus
                    placeholder={t("ask.enter")}
                    value={draft.otherText}
                    disabled={item.answered}
                    onChange={(event) => {
                      setOtherText(questionIndex, event.target.value);
                    }}
                  />
                </div>
              ) : null}

              {!last ? <Separator /> : null}
            </div>
          );
        })}

        {!item.answered ? (
          <Button
            disabled={!complete}
            onClick={() => {
              onRespond(item.payload.id, answers);
            }}
          >
            {t("ask.submit")}
          </Button>
        ) : null}
      </CardContent>
    </Card>
  );
}
