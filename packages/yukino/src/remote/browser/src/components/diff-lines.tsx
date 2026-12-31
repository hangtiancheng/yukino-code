function lineColor(line: string) {
  if (line.startsWith("+ ")) {
    return "bg-success-bg text-diff-added";
  }
  if (line.startsWith("- ")) {
    return "bg-error-bg text-diff-removed";
  }
  return "text-diff-context";
}

export function DiffLines({ text }: { text: string }) {
  return (
    <div
      className="overflow-x-auto font-mono whitespace-pre"
      aria-label="File changes"
    >
      {text.split("\n").map((line, index) => (
        <div key={index} className={lineColor(line)}>
          {line || " "}
        </div>
      ))}
    </div>
  );
}
