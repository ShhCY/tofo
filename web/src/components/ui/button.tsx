import { Slot } from "@radix-ui/react-slot";
import { cva, type VariantProps } from "class-variance-authority";
import { twMerge } from "tailwind-merge";
import type { ComponentProps } from "react";
const variants = cva(
  "inline-flex items-center justify-center gap-2 rounded-lg font-medium whitespace-nowrap disabled:opacity-40 disabled:pointer-events-none transition-colors",
  {
    variants: {
      variant: {
        default: "bg-primary text-black hover:brightness-95",
        outline: "border border-stone-200 bg-transparent hover:bg-stone-800",
        ghost: "hover:bg-stone-800",
      },
      size: { default: "px-4 h-10", sm: "px-3 h-9", icon: "size-9" },
    },
    defaultVariants: { variant: "default", size: "default" },
  },
);
export function Button({
  variant,
  size,
  asChild,
  className,
  ...props
}: ComponentProps<"button"> &
  VariantProps<typeof variants> & { asChild?: boolean }) {
  const C = asChild ? Slot : "button";
  return (
    <C className={twMerge(variants({ variant, size }), className)} {...props} />
  );
}
