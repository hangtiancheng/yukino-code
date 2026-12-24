import { z } from "zod";

const NonEmptyString = z.string().min(1);

const OptionalNonEmptyString = NonEmptyString.optional().catch(undefined);

const EmptyPayload = { html: undefined, title: undefined };

function asPayload(value: unknown): object {
  if (value !== null && typeof value === "object" && !Array.isArray(value)) {
    return value;
  }
  return {};
}

const AppPayload = z
  .object({
    html: OptionalNonEmptyString,
    title: OptionalNonEmptyString,
  })
  .catch(EmptyPayload);

const ResolveInput = z.object({
  resultMeta: AppPayload,
  structuredContent: AppPayload,
  inputHtml: OptionalNonEmptyString,
  inputTitle: OptionalNonEmptyString,
  fallbackTitle: z.string(),
});

export const AppDocumentSchema = z.object({
  html: NonEmptyString,
  title: z.string(),
});

export type AppDocument = z.infer<typeof AppDocumentSchema>;

// Some hosts drop result metadata, so keep the original tool input as a fallback.
export function resolveAppDocument(input: {
  resultMeta?: unknown;
  structuredContent?: unknown;
  inputHtml?: string;
  inputTitle?: string;
  fallbackTitle: string;
}): AppDocument | undefined {
  const parsed = ResolveInput.parse({
    resultMeta: asPayload(input.resultMeta),
    structuredContent: asPayload(input.structuredContent),
    inputHtml: input.inputHtml,
    inputTitle: input.inputTitle,
    fallbackTitle: input.fallbackTitle,
  });
  const html =
    parsed.resultMeta.html ?? parsed.structuredContent.html ?? parsed.inputHtml;
  if (html === undefined) {
    return undefined;
  }
  return AppDocumentSchema.parse({
    html,
    title:
      parsed.resultMeta.title ??
      parsed.structuredContent.title ??
      parsed.inputTitle ??
      parsed.fallbackTitle,
  });
}
