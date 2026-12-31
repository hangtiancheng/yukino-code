import { Button as ButtonPrimitive } from "@base-ui/react/button";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "cn";

export const buttonVariants = cva(
  "focus-ring group/button inline-flex shrink-0 items-center justify-center gap-2 rounded-full text-sm font-medium whitespace-nowrap transition-all select-none disabled:pointer-events-none disabled:opacity-50 [&_svg]:pointer-events-none [&_svg]:shrink-0",
  {
    variants: {
      variant: {
        default:
          "bg-primary text-primary-foreground shadow-sm hover:bg-primary/90 motion-safe:hover:-translate-y-0.5 active:translate-y-0 dark:shadow-none",
        outline:
          "border border-border bg-card text-primary hover:bg-brand-50 motion-safe:hover:-translate-y-0.5 active:translate-y-0 dark:hover:bg-white/6",
        ghost:
          "text-muted-foreground hover:bg-brand-500/8 hover:text-foreground",
      },
      size: { default: "h-10 px-5", sm: "h-9 px-4", icon: "size-9" },
    },
    defaultVariants: { variant: "default", size: "default" },
  },
);

export function Button({
  className,
  variant,
  size,
  ...props
}: ButtonPrimitive.Props & VariantProps<typeof buttonVariants>) {
  return (
    <ButtonPrimitive
      data-slot="button"
      className={cn(buttonVariants({ variant, size }), className)}
      {...props}
    />
  );
}
