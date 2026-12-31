import {
  AlertCircleIcon,
  ImageOffIcon,
  LoaderCircleIcon,
  XIcon,
} from "lucide-react";
import { useEffect, useState } from "react";

import { Button } from "#/components/ui/button.js";
import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogTrigger,
} from "#/components/ui/dialog.js";
import type { DraftImage } from "#/hooks/use-image-uploads.js";

export interface Attachment extends DraftImage {
  file: File;
}

export function ImageAttachment({
  image,
  remove,
}: {
  image: Attachment;
  remove: () => void;
}) {
  const { file, message, path } = image;
  const name = file.name || "image.png";
  const [url, setUrl] = useState<string>();
  const [previewFailed, setPreviewFailed] = useState(false);
  useEffect(() => {
    const preview = URL.createObjectURL(file);
    setUrl(preview);
    return () => {
      URL.revokeObjectURL(preview);
    };
  }, [file]);
  return (
    <div className="relative shrink-0">
      <Dialog>
        <DialogTrigger
          disabled={previewFailed}
          render={
            <Button
              className="size-16 overflow-hidden rounded-xl border-border bg-surface hover:border-accent"
              aria-label={
                previewFailed
                  ? `Preview unavailable for ${name}`
                  : `Preview ${name}`
              }
            />
          }
        >
          {previewFailed ? (
            <ImageOffIcon className="size-5 text-muted" />
          ) : (
            <img
              src={url}
              alt={name}
              className="size-full object-cover"
              onError={() => {
                setPreviewFailed(true);
              }}
            />
          )}
          {!path && !previewFailed && (
            <span className="absolute inset-0 grid place-items-center rounded-xl bg-black/45 text-white">
              {message ? (
                <AlertCircleIcon className="size-5" />
              ) : (
                <LoaderCircleIcon className="size-5 animate-spin" />
              )}
              <span className="sr-only">{message || "Uploading"}</span>
            </span>
          )}
        </DialogTrigger>
        <DialogContent className="max-h-[90dvh] overflow-auto rounded-2xl bg-panel sm:max-w-3xl">
          <DialogTitle className="truncate pr-10">{name}</DialogTitle>
          <img
            src={url}
            alt={name}
            className="mx-auto max-h-[72dvh] rounded-lg object-contain"
          />
        </DialogContent>
      </Dialog>
      <Button
        type="button"
        aria-label={`Remove ${name}`}
        size="icon-xs"
        className="absolute -top-2 -right-2 rounded-full border-border bg-panel text-foreground shadow-sm hover:bg-error-bg hover:text-error"
        onClick={remove}
      >
        <XIcon />
      </Button>
    </div>
  );
}
