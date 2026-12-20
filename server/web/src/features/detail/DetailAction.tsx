import type { ComponentProps } from "react";
import { Button } from "@/components/Button";

export function DetailAction(props: Omit<ComponentProps<typeof Button>, "size" | "variant" | "className">) {
  return (
    <Button
      {...props}
      variant="ghost"
      size="custom"
      className="min-h-11 gap-2 px-2 text-sm font-medium phone:flex-col phone:gap-1 phone:px-1 phone:text-xs tv:min-h-16 tv:flex-col"
    />
  );
}
