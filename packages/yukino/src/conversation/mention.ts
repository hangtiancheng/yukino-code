import { AT_REF_RE } from "./constants.js";

export function formatAtMention(path: string, range = ""): string {
  const mention = `@${path}${range}`;
  if (mention.match(AT_REF_RE)?.[0] === mention) {
    return mention;
  }
  const quote = path.includes("'") ? '"' : "'";
  return quote + mention + quote;
}
