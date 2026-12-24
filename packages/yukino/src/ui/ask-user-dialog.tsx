import { Box, Text, useInput } from "ink";
import type { DOMElement } from "ink";
import { useRef, useState } from "react";
import type { RefObject } from "react";

import { formatQuestionAnswer } from "@/tools/question.js";
import type { Question } from "@/tools/question.js";
import { ICONS, OTHER_LABEL, THEME } from "@/ui/constants.js";
import { SelectorFrame } from "@/ui/selector-frame.js";
import { plainTerminalLine, visibleWidth } from "@/ui/terminal-text.js";
import { TextField } from "@/ui/text-field.js";
import { useTerminalDimensions } from "@/ui/use-terminal-layout.js";
import { plainTerminalText } from "@/utils/index.js";

interface Props {
  questions: Question[];
  onComplete: (answers: Record<string, string>) => void;
}

interface QuestionState {
  cursor: number;
  selected: string[];
  customAnswer: string;
  editing: boolean;
  invalid?: boolean;
  answer?: string;
}

function QuestionProgress({
  states,
  currentIndex,
}: {
  states: QuestionState[];
  currentIndex: number;
}) {
  const { columns } = useTerminalDimensions();
  const labels = states.map(
    (state, index) =>
      `${state.answer === undefined ? "☐" : "☑"} Q${String(index + 1)}`,
  );
  labels.push("✓ Submit");
  if (visibleWidth(labels.join("  ")) + 2 > columns) {
    return (
      <Text color={THEME.accent} wrap="truncate-end">
        {labels[currentIndex]} ({currentIndex + 1}/{labels.length})
      </Text>
    );
  }

  return (
    <Text wrap="truncate-end">
      {labels.map((label, index) => (
        <Text
          key={label}
          color={
            index === currentIndex
              ? THEME.accent
              : states[index]?.answer !== undefined
                ? THEME.success
                : THEME.dim
          }
          bold={index === currentIndex}
        >
          {index > 0 ? "  " : ""}
          {label}
        </Text>
      ))}
    </Text>
  );
}

function QuestionOptions({
  question,
  state,
  focusRef,
  onTextChange,
  onTextSubmit,
  onTextEscape,
}: {
  question: Question;
  state: QuestionState;
  focusRef: RefObject<DOMElement | null>;
  onTextChange: (value: string) => void;
  onTextSubmit: (value: string) => void;
  onTextEscape: () => void;
}) {
  const [heading, ...detail] = plainTerminalText(question.question).split("\n");
  const options = question.allowCustomAnswer
    ? [...question.options, { label: OTHER_LABEL }]
    : question.options;

  return (
    <Box flexDirection="column">
      <Text bold wrap="wrap">
        {heading}
      </Text>
      {detail.length > 0 && (
        <Text color={THEME.muted} wrap="wrap">
          {detail.join("\n")}
        </Text>
      )}
      <Box flexDirection="column" marginTop={1} paddingLeft={1}>
        {options.map((option, index) => {
          const focused = state.cursor === index;
          const selected = state.selected.includes(option.label);
          const checked =
            question.multiSelect && index < question.options.length
              ? selected
                ? "☑ "
                : "☐ "
              : "";
          return (
            <Box
              key={index}
              ref={focused && !state.editing ? focusRef : undefined}
              flexDirection="column"
            >
              <Text
                color={
                  focused ? THEME.accent : selected ? THEME.success : THEME.text
                }
                bold={focused}
                wrap="truncate-end"
              >
                {focused ? ICONS.arrow : " "}{" "}
                {index < 9 ? `${String(index + 1)}. ` : ""}
                {checked}
                {plainTerminalLine(option.label)}
              </Text>
              {option.description && (
                <Box paddingLeft={2}>
                  <Text color={THEME.muted} wrap="wrap">
                    {plainTerminalText(option.description)}
                  </Text>
                </Box>
              )}
            </Box>
          );
        })}
        {state.editing && (
          <Box ref={focusRef} flexDirection="column">
            <TextField
              indent={4}
              prompt={`${ICONS.arrow} `}
              initialValue={state.customAnswer}
              onChange={onTextChange}
              onSubmit={onTextSubmit}
              onEscape={onTextEscape}
            />
          </Box>
        )}
        {state.invalid && (
          <Text color={THEME.warning}>
            {state.editing
              ? "Enter a custom answer."
              : "Choose at least one option."}
          </Text>
        )}
      </Box>
    </Box>
  );
}

export function AskUserDialog({ questions, onComplete }: Props) {
  const completed = useRef(false);
  const focusRef = useRef<DOMElement>(null);
  const [currentIndex, setCurrentIndex] = useState(0);
  const [cancelSelected, setCancelSelected] = useState(false);
  const [states, setStates] = useState<QuestionState[]>(() =>
    questions.map(() => ({
      cursor: 0,
      selected: [],
      customAnswer: "",
      editing: false,
    })),
  );
  const single = questions.length === 1;
  const question = questions[currentIndex];
  const state = states[currentIndex];
  const firstUnanswered = states.findIndex(
    (entry) => entry.answer === undefined,
  );

  const update = (patch: Partial<QuestionState>) => {
    setStates((previous) =>
      previous.map((entry, index) =>
        index === currentIndex ? { ...entry, ...patch } : entry,
      ),
    );
  };

  const finish = (answers: Record<string, string>) => {
    if (!completed.current) {
      completed.current = true;
      onComplete(answers);
    }
  };

  const commit = (selected: string[], customAnswer?: string) => {
    const answer = formatQuestionAnswer(selected, customAnswer);
    if (!answer) {
      update({ invalid: true });
      return;
    }
    if (single) {
      finish({ [question.question]: answer });
    } else {
      update({ answer, selected, editing: false });
      setCurrentIndex(currentIndex + 1);
      setCancelSelected(false);
    }
  };

  useInput((input, key) => {
    if (state?.editing || completed.current) {
      return;
    }
    if (key.escape) {
      finish({});
    } else if (!single && (key.tab || key.leftArrow || key.rightArrow)) {
      const direction = key.leftArrow || (key.tab && key.shift) ? -1 : 1;
      setCurrentIndex(
        Math.max(0, Math.min(currentIndex + direction, questions.length)),
      );
    } else if (!question) {
      if (key.upArrow || key.downArrow) {
        setCancelSelected(key.downArrow);
      } else if (key.return) {
        if (cancelSelected) {
          finish({});
        } else if (firstUnanswered >= 0) {
          setCurrentIndex(firstUnanswered);
        } else {
          finish(
            Object.fromEntries(
              questions.map((entry, index) => [
                entry.question,
                states[index].answer ?? "",
              ]),
            ),
          );
        }
      }
    } else {
      const count =
        question.options.length + Number(Boolean(question.allowCustomAnswer));
      const shortcut =
        !key.ctrl && !key.meta && /^[1-9]$/.test(input)
          ? Number(input) - 1
          : -1;
      const toggle = (cursor: number, label: string) => {
        const selected = state.selected.includes(label)
          ? state.selected.filter((value) => value !== label)
          : [...state.selected, label];
        update({ cursor, selected, answer: undefined, invalid: false });
      };

      if (shortcut >= 0 && shortcut < count) {
        const option = question.options[shortcut];
        if (!option) {
          update({ cursor: shortcut });
        } else if (question.multiSelect) {
          toggle(shortcut, option.label);
        } else {
          commit([option.label]);
        }
      } else if (count > 0 && (key.upArrow || key.downArrow)) {
        const direction = key.upArrow ? -1 : 1;
        update({ cursor: (state.cursor + direction + count) % count });
      } else {
        const option = question.options[state.cursor];
        if (input === " " && option && question.multiSelect) {
          toggle(state.cursor, option.label);
        } else if (key.return) {
          if (!option && question.allowCustomAnswer) {
            update({ editing: true, invalid: false });
          } else if (question.multiSelect) {
            commit(state.selected);
          } else if (option) {
            commit([option.label]);
          }
        }
      }
    }
  });

  if (questions.length === 0) {
    return null;
  }

  const hint = state?.editing
    ? "Enter confirm · Esc back to choices"
    : [
        question?.multiSelect ? "Space toggle · Enter confirm" : "Enter select",
        "↑↓ move",
        !single && "←→/Tab switch",
        "Esc cancel",
      ]
        .filter(Boolean)
        .join(" · ");

  return (
    <SelectorFrame
      focusRef={focusRef}
      hint={hint}
      title={single ? undefined : "Answer questions"}
    >
      {!single && (
        <QuestionProgress states={states} currentIndex={currentIndex} />
      )}
      {question ? (
        <QuestionOptions
          question={question}
          state={state}
          focusRef={focusRef}
          onTextChange={(customAnswer) => {
            update({ customAnswer, invalid: false });
          }}
          onTextSubmit={(value) => {
            commit(question.multiSelect ? state.selected : [], value);
          }}
          onTextEscape={() => {
            update({ editing: false, invalid: false });
          }}
        />
      ) : (
        <Box flexDirection="column" gap={1}>
          <Text bold>Review your answers</Text>
          <Box flexDirection="column">
            {questions.map((entry, index) => (
              <Box key={index} flexDirection="column">
                <Text>{plainTerminalText(entry.question)}</Text>
                <Text
                  color={
                    states[index].answer === undefined
                      ? THEME.dim
                      : THEME.success
                  }
                >
                  {ICONS.arrow}{" "}
                  {plainTerminalText(states[index].answer ?? "Unanswered")}
                </Text>
              </Box>
            ))}
          </Box>
          <Box flexDirection="column">
            <Box ref={cancelSelected ? undefined : focusRef}>
              <Text color={cancelSelected ? THEME.muted : THEME.accent}>
                {cancelSelected ? " " : ICONS.arrow}{" "}
                {firstUnanswered >= 0
                  ? "Answer remaining questions"
                  : "Submit answers"}
              </Text>
            </Box>
            <Box ref={cancelSelected ? focusRef : undefined}>
              <Text color={cancelSelected ? THEME.accent : THEME.muted}>
                {cancelSelected ? ICONS.arrow : " "} Cancel
              </Text>
            </Box>
          </Box>
        </Box>
      )}
    </SelectorFrame>
  );
}
