import { request as httpRequest, type IncomingMessage } from "node:http";
import { request as httpsRequest } from "node:https";
import { buffer } from "node:stream/consumers";

import type { SignedRequest } from "./s3.js";

/** Preserve the signed request path and the object's original content encoding. */
export async function fetchS3(signed: SignedRequest, signal: AbortSignal) {
  const request = signed.origin.startsWith("https:")
    ? httpsRequest
    : httpRequest;
  const response = await new Promise<IncomingMessage>((resolve, reject) => {
    const req = request(
      signed.origin,
      {
        path: signed.path,
        method: signed.method,
        headers: { "accept-encoding": "identity", ...signed.headers },
        signal,
      },
      resolve,
    );
    req.on("error", reject);
    req.end(signed.body);
  });
  const headers: Record<string, string> = {};
  for (const [name, value] of Object.entries(response.headers)) {
    if (value !== undefined) {
      headers[name] = Array.isArray(value) ? value.join(", ") : value;
    }
  }
  return {
    status: response.statusCode!,
    headers,
    body: await buffer(response),
  };
}
