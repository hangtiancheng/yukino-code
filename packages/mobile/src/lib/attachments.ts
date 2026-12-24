import { i18n } from "./i18n";

export interface DraftImage {
  clientId: string;
  uri: string;
  name: string;
  base64?: string;
  path?: string;
  error?: string;
}

export function finishUpload(
  images: DraftImage[],
  clientId: string,
  result: { path?: string; message?: string },
) {
  return images.map((image) =>
    image.clientId !== clientId || image.path || image.error
      ? image
      : result.path
        ? { ...image, base64: undefined, path: result.path }
        : {
            ...image,
            error: result.message?.trim()
              ? result.message
              : i18n.t("images.failed"),
          },
  );
}
