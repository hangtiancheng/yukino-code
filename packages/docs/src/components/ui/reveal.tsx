import { cn } from "cn";
import type { ReactNode } from "react";
export function Reveal({
  className,
  children,
  delay = 0,
}: {
  className?: string;
  children?: ReactNode;
  delay?: number;
}) {
  return (
    <div
      className={cn("reveal-on-scroll", className)}
      style={{ animationDelay: delay + "s" }}
    >
      {children}
    </div>
  );
}
