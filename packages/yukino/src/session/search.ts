import { SESSION_SEARCH_WHITESPACE_RE } from "@/session/constants.js";

export function normalizeSessionSearchText(text: string): string {
  return text.normalize("NFC").toLowerCase();
}

export function splitSessionSearchTerms(query: string): string[] {
  return normalizeSessionSearchText(query)
    .trim()
    .split(SESSION_SEARCH_WHITESPACE_RE)
    .filter(Boolean);
}
