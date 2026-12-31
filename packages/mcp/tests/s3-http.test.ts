import { describe, expect, it } from "vitest";

import { serveHttp } from "./helpers.js";

import { fetchS3 } from "@/tools/minio/http.js";
import { buildCanonicalUri, signRequest } from "@/tools/minio/s3.js";

describe("S3 HTTP transport", () => {
  it.each(["a/../file", "./file", "a/./file", "a//b"])(
    "preserves the signed object key %s",
    async (key) => {
      let receivedUrl = "";
      const endpoint = await serveHttp((req, res) => {
        receivedUrl = req.url!;
        res.end("object bytes");
      });
      const signed = signRequest({
        endpoint,
        method: "PUT",
        canonicalUri: buildCanonicalUri({ bucket: "data", key }),
        query: { versionId: "a+b" },
        payload: Buffer.from("upload"),
        credentials: { accessKey: "a", secretKey: "b", region: "us-east-1" },
      });
      const response = await fetchS3(signed, AbortSignal.timeout(1000));
      expect(response.body.toString()).toBe("object bytes");
      expect(receivedUrl).toBe(`/data/${key}?versionId=a%2Bb`);
    },
  );
});
