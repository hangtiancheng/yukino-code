import { Badge } from "@/components/ui/badge";
import type { ReactNode } from "react";
import { Reveal } from "./reveal";
import { cn } from "cn";

export function Section({
  id,
  children,
  className,
}: {
  id?: string;
  children?: ReactNode;
  className?: string;
}) {
  return (
    <section id={id} className={cn("relative py-16 sm:py-24", className)}>
      {children}
    </section>
  );
}

export function SectionHeader({
  eyebrow,
  title,
  description,
  align = "center",
}: {
  eyebrow?: string;
  title?: ReactNode;
  description?: ReactNode;
  align?: "center" | "left";
}) {
  return (
    <div
      className={cn(
        "docs-container",
        align === "center" ? "text-center" : "text-left",
      )}
    >
      <div className={cn("max-w-3xl", align === "center" && "mx-auto")}>
        {eyebrow ? (
          <Reveal>
            <Badge>{eyebrow}</Badge>
          </Reveal>
        ) : null}
        <Reveal delay={0.05}>
          <h2 className="mt-5 text-3xl font-semibold tracking-[-0.03em] text-balance text-foreground sm:text-4xl md:text-[2.6rem] md:leading-[1.1]">
            {title}
          </h2>
        </Reveal>
        {description ? (
          <Reveal delay={0.1}>
            <p className="mt-5 text-base leading-relaxed text-pretty text-muted-foreground sm:text-lg">
              {description}
            </p>
          </Reveal>
        ) : null}
      </div>
    </div>
  );
}
