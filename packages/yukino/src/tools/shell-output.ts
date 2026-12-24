const encoder = new TextEncoder();

export function utf8ByteLength(value: string): number {
  return Buffer.byteLength(value, "utf8");
}

/** Return a UTF-8-safe prefix whose encoded size does not exceed maxBytes. */
export function takeUtf8Prefix(value: string, maxBytes: number): string {
  if (maxBytes <= 0) {
    return "";
  }
  if (value.length <= maxBytes && utf8ByteLength(value) <= maxBytes) {
    return value;
  }
  const { read } = encoder.encodeInto(
    value,
    new Uint8Array(Math.floor(maxBytes)),
  );
  return value.slice(0, read);
}

export function formatShellOutput(
  prompt: string,
  command: string,
  stdout: string,
  stderr: string,
  truncated: boolean,
): string {
  let output = `${prompt}${command}\n`;
  if (stdout) {
    output += stdout;
  }
  if (stderr) {
    output += stderr;
  }
  if (truncated) {
    output += "\n\n[Output truncated after 10 MB]";
  }
  return output;
}
