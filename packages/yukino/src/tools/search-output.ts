import { MAX_SEARCH_OUTPUT_BYTES } from "@/tools/constants.js";
import { utf8ByteLength } from "@/tools/shell-output.js";

export class SearchOutput {
  readonly lines: string[] = [];
  private bytes = 0;
  limit: "matches" | "bytes" | undefined;

  constructor(private readonly maxMatches: number) {}

  get remaining() {
    return {
      maxMatches: this.maxMatches - this.lines.length,
      maxBytes:
        MAX_SEARCH_OUTPUT_BYTES - this.bytes - Number(this.lines.length > 0),
    };
  }

  append(line: string): boolean {
    if (this.lines.length >= this.maxMatches) {
      this.limit = "matches";
      return false;
    }
    const bytes = utf8ByteLength(line) + Number(this.lines.length > 0);
    if (this.bytes + bytes > MAX_SEARCH_OUTPUT_BYTES) {
      this.limit = "bytes";
      return false;
    }
    this.lines.push(line);
    this.bytes += bytes;
    return true;
  }
}
