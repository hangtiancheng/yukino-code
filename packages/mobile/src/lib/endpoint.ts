import type en from "~/locales/en.json";

export class InviteError extends Error {
  constructor(readonly key: keyof typeof en.connect) {
    super(key);
  }
}

export interface Endpoint {
  host: string;
  socket: string;
  auth: string;
  lan: boolean;
  secure: boolean;
}

function isLocal(host: string) {
  if (host === "localhost" || host.endsWith(".local") || host === "[::1]")
    return true;
  if (/^\[(?:f[cd][\da-f]{2}|fe[89ab][\da-f]):/i.test(host)) return true;
  if (!/^\d+\.\d+\.\d+\.\d+$/.test(host)) return false;
  const [a, b] = host.split(".").map(Number);
  return (
    a === 10 ||
    a === 127 ||
    (a === 192 && b === 168) ||
    (a === 172 && b >= 16 && b <= 31) ||
    (a === 169 && b === 254) ||
    (a === 100 && b >= 64 && b <= 127)
  );
}

export function parseInvite(invite: string): Endpoint {
  let url: URL;
  try {
    url = new URL(invite.trim());
  } catch {
    throw new InviteError("fullLink");
  }
  const secure = url.protocol === "https:" || url.protocol === "wss:";
  if (
    (!secure && !["http:", "ws:"].includes(url.protocol)) ||
    url.username ||
    url.password ||
    !["/", "/ws"].includes(url.pathname)
  ) {
    throw new InviteError("invalidLink");
  }
  if (["0.0.0.0", "[::]"].includes(url.hostname))
    throw new InviteError("bindAddress");
  const lan = isLocal(url.hostname);
  if (!secure && !lan) throw new InviteError("httpsRequired");
  const token =
    new URLSearchParams(url.hash.slice(1)).get("token") ??
    url.searchParams.get("token");
  if (!token || !/^[\w-]{1,512}$/.test(token))
    throw new InviteError("invalidToken");
  const { host } = url;
  return {
    host,
    secure,
    lan,
    socket: `ws${secure ? "s" : ""}://${host}/ws?token=${token}`,
    auth: `http${secure ? "s" : ""}://${host}/auth?token=${token}`,
  };
}
