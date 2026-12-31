import type { ReactNode } from "react";

import {
  Dialog,
  DialogContent,
  DialogTitle,
  DialogDescription,
} from "#/components/ui/dialog.js";
import { ModalCloseContext } from "#/lib/modal-context.js";

interface ModalProps {
  label: string;
  children: ReactNode;
  onEscape?: () => void;
  maxWidth?: "max-w-lg" | "max-w-sm" | "max-w-2xl";
}
export function Modal({
  label,
  children,
  onEscape,
  maxWidth = "max-w-lg",
}: ModalProps) {
  return (
    <Dialog
      open
      disablePointerDismissal
      onOpenChange={(open, details) => {
        if (
          !open &&
          (details.reason === "escape-key" || details.reason === "close-press")
        ) {
          onEscape?.();
        }
      }}
    >
      <ModalCloseContext.Provider value={() => onEscape?.()}>
        <DialogContent
          aria-label={label}
          showCloseButton={!!onEscape}
          finalFocus={() =>
            document.querySelector<HTMLElement>(
              'textarea[aria-label="Message input"]',
            )
          }
          className={`flex max-h-[88dvh] w-[calc(100%-1.5rem)] flex-col gap-0 overflow-hidden rounded-2xl border border-border bg-panel p-0 text-foreground shadow-2xl ${maxWidth}`}
        >
          {children}
        </DialogContent>
      </ModalCloseContext.Provider>
    </Dialog>
  );
}
export function ModalHeader({
  title,
  subtitle,
}: {
  title: string;
  subtitle?: string;
}) {
  return (
    <div className="border-b border-border/70 py-5 pr-12 pl-5 sm:pl-6">
      <DialogTitle className="text-lg font-semibold tracking-tight text-bright">
        {title}
      </DialogTitle>
      {subtitle && (
        <DialogDescription className="mt-1.5 text-xs leading-relaxed text-muted">
          {subtitle}
        </DialogDescription>
      )}
    </div>
  );
}
