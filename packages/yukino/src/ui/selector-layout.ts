export function selectorChrome(
  rows: number,
  subtitle: boolean,
  hasTitle = true,
) {
  const borders = rows >= 9;
  const title = hasTitle && rows >= 2;
  const hint = rows >= 3;
  const detail = subtitle && rows >= 8;
  const gap = title && rows >= 11;
  return {
    borders,
    title,
    hint,
    detail,
    gap,
    height:
      Number(borders) * 2 +
      Number(title) +
      Number(hint) +
      Number(detail) +
      Number(gap),
  };
}
