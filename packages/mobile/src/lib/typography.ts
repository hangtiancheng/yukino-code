export function fallbackMono(ios: boolean, fonts: readonly string[]) {
  if (!ios) return "monospace";
  return (
    ["SF Mono", "Menlo", "Monaco"].find((name) => fonts.includes(name)) ??
    "ui-monospace"
  );
}
