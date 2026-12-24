import { z } from "zod";

export const QuestionSchema = z.strictObject({
  question: z.string(),
  options: z.array(
    z.strictObject({ label: z.string(), description: z.string().optional() }),
  ),
  multiSelect: z.boolean(),
  allowCustomAnswer: z.boolean().optional(),
});

export type Question = z.infer<typeof QuestionSchema>;

export function formatQuestionAnswer(
  selected: readonly string[],
  customAnswer = "",
): string {
  const custom = customAnswer.trim();
  return custom ? [...selected, custom].join(", ") : selected.join(", ");
}
