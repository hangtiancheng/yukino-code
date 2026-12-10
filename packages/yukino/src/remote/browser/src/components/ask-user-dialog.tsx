import { useId, useState } from "react";

import { Button } from "#/components/ui/button.js";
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
  connected: boolean;
  onAnswer: (id: string, answers: Record<string, string>) => void;
}

export function AskUserDialog({
  item,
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
      className="request-panel"
    >
      <h2 id={titleId} className="request-title">
        {title}
      </h2>
      {detail.length > 0 && (
        <p className="mt-1 text-sm whitespace-pre-wrap text-muted">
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
              className="request-option flex-col items-start gap-0.5 text-left"
              onClick={() => {
                onAnswer(item.id, { [fixed.question]: option.label });
              }}
            >
              <OptionText {...option} />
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
  const name = useId();
  const type = question.multiSelect ? "checkbox" : "radio";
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
      <div className="grid gap-2">
        {question.options.map((option, index) => (
          <label key={index} className="request-option gap-3">
            <input
              type={type}
              name={name}
              checked={draft.selected.includes(option.label)}
              className="request-control"
              onChange={(event) => {
                const selected = event.target.checked
                  ? [...draft.selected, option.label]
                  : draft.selected.filter((label) => label !== option.label);
                onChange(
                  question.multiSelect
                    ? { selected }
                    : { selected: [option.label], custom: false },
                );
              }}
            />
            <OptionText {...option} />
          </label>
        ))}
        {question.allowCustomAnswer && (
          <div>
            <label className="request-option gap-3">
              <input
                type={type}
                name={name}
                checked={draft.custom}
                className="request-control"
                onChange={(event) => {
                  onChange(
                    question.multiSelect
                      ? { custom: event.target.checked }
                      : { custom: true, selected: [] },
                  );
                }}
              />
              <OptionText label="Other" />
            </label>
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
          </div>
        )}
      </div>
    </fieldset>
  );
}
