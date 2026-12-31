export function invitationToken(value: string, origin: string): string | null {
  let url: URL;
  try {
    url = new URL(value);
  } catch {
    return null;
  }
  if (
    url.origin !== origin ||
    (url.protocol !== "https:" && url.protocol !== "http:")
  ) {
    return null;
  }
  return new URLSearchParams(url.hash.slice(1)).get("token") || null;
}
