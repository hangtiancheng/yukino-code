import { Checkbox } from "@base-ui/react/checkbox";
import { Radio } from "@base-ui/react/radio";
import { RadioGroup } from "@base-ui/react/radio-group";
import { CheckIcon, ShieldQuestionIcon, ChevronRightIcon } from "lucide-react";
import { useId, useState } from "react";

import { Button } from "#/components/ui/button.js";
import { Label } from "#/components/ui/label.js";
import { Textarea } from "#/components/ui/textarea.js";
import type { AskUserItem } from "#/types.js";
import { formatQuestionAnswer } from "@/tools/question.js";
import type { Question } from "@/tools/question.js";

interface QuestionDraft {
  selected: string[];
  custom: boolean;
  text: string;
}

interface AskUserDialogProps {
  item: AskUserItem;
  trust?: boolean;
  connected: boolean;
  onAnswer: (id: string, answers: Record<string, string>) => void;
}

export function AskUserDialog({
  item,
  trust,
  connected,
  onAnswer,
}: AskUserDialogProps) {
  const titleId = useId();
  const [drafts, setDrafts] = useState<QuestionDraft[]>(() =>
    item.questions.map(() => ({ selected: [], custom: false, text: "" })),
  );
  const single = item.questions.length === 1 ? item.questions[0] : undefined;
  const fixed =
    single && !single.multiSelect && !single.allowCustomAnswer
      ? single
      : undefined;
  const [title, ...detail] = single?.question.split("\n") ?? [
    "Questions from Yukino",
  ];
  const answers = drafts.map(({ selected, custom, text }) =>
    formatQuestionAnswer(selected, custom ? text : ""),
  );

  if (item.status !== "pending") {
    return (
      <div className="request-result">
        <span>{title}</span>
        <span className="text-xs">
          {item.selection
            ? `Selected ${item.selection}`
            : item.status === "answered"
              ? "Answered"
              : "Closed without an answer"}
        </span>
      </div>
    );
  }

  return (
    <section
      id={item.id}
      aria-labelledby={titleId}
      tabIndex={-1}
      className={trust ? "request-panel request-panel--trust" : "request-panel"}
    >
      {trust && (
        <ShieldQuestionIcon className="mb-4 size-10 rounded-xl bg-selected p-2 text-accent" />
      )}
      <h2 id={titleId} className="request-title">
        {title}
      </h2>
      {detail.length > 0 && (
        <p className="mt-2 font-mono text-xs leading-6 whitespace-pre-wrap text-muted">
          {detail.join("\n")}
        </p>
      )}
      {!connected && (
        <p className="mt-2 text-sm text-warning">Waiting for the connection…</p>
      )}
      {fixed ? (
        <div className="mt-4 grid gap-2">
          {fixed.options.map((option, index) => (
            <Button
              key={index}
              type="button"
              disabled={!connected}
              className="request-option justify-between gap-2 text-left"
              onClick={() => {
                onAnswer(item.id, { [fixed.question]: option.label });
              }}
            >
              <OptionText {...option} />
              <ChevronRightIcon className="ml-auto self-center text-muted" />
            </Button>
          ))}
        </div>
      ) : (
        <form
          className="mt-4"
          onSubmit={(event) => {
            event.preventDefault();
            if (connected && answers.every(Boolean)) {
              onAnswer(
                item.id,
                Object.fromEntries(
                  item.questions.map((question, index) => [
                    question.question,
                    answers[index],
                  ]),
                ),
              );
            }
          }}
        >
          <fieldset disabled={!connected} className="min-w-0 space-y-4">
            {item.questions.map((question, index) => (
              <QuestionRow
                key={index}
                question={question}
                visibleTitle={!single}
                draft={drafts[index]}
                onChange={(patch) => {
                  setDrafts((previous) =>
                    previous.map((draft, row) =>
                      row === index ? { ...draft, ...patch } : draft,
                    ),
                  );
                }}
              />
            ))}
            <div className="flex flex-wrap justify-end gap-2 border-t border-border pt-3">
              <Button
                type="button"
                variant="ghost"
                size="sm"
                onClick={() => {
                  onAnswer(item.id, {});
                }}
              >
                Cancel
              </Button>
              <Button
                type="submit"
                variant="default"
                size="sm"
                disabled={!connected || !answers.every(Boolean)}
              >
                {single ? "Send answer" : "Send answers"}
              </Button>
            </div>
          </fieldset>
        </form>
      )}
    </section>
  );
}

function OptionText({
  label,
  description,
}: {
  label: string;
  description?: string;
}) {
  return (
    <span className="min-w-0">
      <span className="block text-sm font-medium text-bright">{label}</span>
      {description && (
        <span className="mt-0.5 block text-xs leading-relaxed text-muted">
          {description}
        </span>
      )}
    </span>
  );
}

function QuestionRow({
  question,
  visibleTitle,
  draft,
  onChange,
}: {
  question: Question;
  visibleTitle: boolean;
  draft: QuestionDraft;
  onChange: (patch: Partial<QuestionDraft>) => void;
}) {
  const choices = (
    <div className="grid gap-2">
      {[
        ...question.options,
        ...(question.allowCustomAnswer ? [{ label: "Other" }] : []),
      ].map((option, index) => {
        const custom = index === question.options.length;
        const checked = custom
          ? draft.custom
          : draft.selected.includes(option.label);
        return (
          <Label key={index} className="request-option gap-3">
            {question.multiSelect ? (
              <Checkbox.Root
                className="request-control rounded-sm"
                checked={checked}
                onCheckedChange={(next) => {
                  if (custom) {
                    onChange({ custom: next });
                  } else {
                    onChange({
                      selected: next
                        ? [...draft.selected, option.label]
                        : draft.selected.filter(
                            (label) => label !== option.label,
                          ),
                    });
                  }
                }}
              >
                <Checkbox.Indicator>
                  <CheckIcon className="size-3" />
                </Checkbox.Indicator>
              </Checkbox.Root>
            ) : (
              <Radio.Root
                className="request-control rounded-full"
                value={index}
              >
                <Radio.Indicator className="size-1.5 rounded-full bg-accent-contrast" />
              </Radio.Root>
            )}
            <OptionText {...option} />
          </Label>
        );
      })}
    </div>
  );
  return (
    <fieldset className="min-w-0">
      <legend
        className={
          visibleTitle
            ? "mb-2 font-medium whitespace-pre-wrap text-bright"
            : "sr-only"
        }
      >
        {question.question}
      </legend>
      {question.multiSelect && (
        <p className="mb-2 text-xs text-muted">Select all that apply.</p>
      )}
      {question.multiSelect ? (
        choices
      ) : (
        <RadioGroup
          aria-label={question.question}
          value={
            draft.custom
              ? question.options.length
              : question.options.findIndex((option) =>
                  draft.selected.includes(option.label),
                )
          }
          onValueChange={(index) => {
            const option = question.options[index];
            onChange(
              option
                ? { selected: [option.label], custom: false }
                : { selected: [], custom: true },
            );
          }}
        >
          {choices}
        </RadioGroup>
      )}
      {draft.custom && (
        <Textarea
          aria-label="Custom answer"
          className="mt-2 min-h-16 w-full resize-y bg-bg"
          value={draft.text}
          onChange={(event) => {
            onChange({ text: event.target.value });
          }}
          placeholder="Write your answer"
        />
      )}
    </fieldset>
  );
}
