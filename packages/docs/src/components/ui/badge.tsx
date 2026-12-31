import { mergeProps } from "@base-ui/react/merge-props";
import { useRender } from "@base-ui/react/use-render";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "cn";

const badgeVariants = cva(
  "inline-flex w-fit items-center gap-1.5 rounded-full border px-3 py-1 text-xs font-medium",
  {
    variants: {
      variant: {
        default:
          "border-brand-500/25 bg-brand-50 tracking-wide text-brand-700 dark:border-brand-300/15 dark:bg-white/3 dark:text-brand-200",
        outline:
          "rounded-lg border-border bg-card px-2.5 py-1.5 font-mono font-normal text-foreground",
        secondary:
          "rounded-lg border-brand-950/8 bg-brand-50/60 px-2.5 py-1.5 font-mono text-[11px] font-normal dark:border-white/8 dark:bg-white/3",
      },
    },
  },
);

export function Badge({
  className,
  variant = "default",
  render,
  ...props
}: useRender.ComponentProps<"span"> & VariantProps<typeof badgeVariants>) {
  return useRender({
    defaultTagName: "span",
    props: mergeProps<"span">(
      { className: cn(badgeVariants({ variant }), className) },
      props,
    ),
    render,
    state: { slot: "badge", variant },
  });
}
