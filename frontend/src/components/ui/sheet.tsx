"use client";

import * as React from "react";
import { Dialog as BaseDialog } from "@base-ui/react/dialog";
import { X } from "lucide-react";
import { cn } from "@/lib/utils";

const Sheet = BaseDialog.Root;
const SheetTrigger = BaseDialog.Trigger;
const SheetClose = BaseDialog.Close;

interface SheetContentProps extends React.ComponentPropsWithoutRef<typeof BaseDialog.Popup> {
  side?: "left" | "right" | "bottom" | "top";
}

const sideClasses: Record<NonNullable<SheetContentProps["side"]>, string> = {
  right: "inset-y-0 right-0 h-full w-80 max-w-[85vw] border-l",
  left: "inset-y-0 left-0 h-full w-80 max-w-[85vw] border-r",
  bottom: "inset-x-0 bottom-0 max-h-[85vh] rounded-t-2xl border-t overflow-y-auto",
  top: "inset-x-0 top-0 max-h-[85vh] rounded-b-2xl border-b overflow-y-auto",
};

function SheetContent({ side = "right", className, children, ...props }: SheetContentProps) {
  return (
    <BaseDialog.Portal>
      <BaseDialog.Backdrop className="fixed inset-0 z-50 bg-black/70 backdrop-blur-sm transition-opacity data-[starting-style]:opacity-0 data-[ending-style]:opacity-0" />
      <BaseDialog.Popup
        className={cn(
          "fixed z-50 border-border bg-card p-6 text-card-foreground shadow-2xl transition-all",
          sideClasses[side],
          className
        )}
        {...props}
      >
        {children}
        <BaseDialog.Close
          className="absolute right-4 top-4 rounded-lg p-1.5 text-muted-foreground transition-colors hover:bg-accent hover:text-foreground"
          aria-label="Cerrar"
        >
          <X className="h-4 w-4" />
        </BaseDialog.Close>
      </BaseDialog.Popup>
    </BaseDialog.Portal>
  );
}

function SheetHeader({ className, ...props }: React.HTMLAttributes<HTMLDivElement>) {
  return <div className={cn("mb-4 flex flex-col space-y-1.5", className)} {...props} />;
}

function SheetTitle({
  className,
  ...props
}: React.ComponentPropsWithoutRef<typeof BaseDialog.Title>) {
  return (
    <BaseDialog.Title
      className={cn("text-base font-semibold leading-none tracking-tight", className)}
      {...props}
    />
  );
}

function SheetDescription({
  className,
  ...props
}: React.ComponentPropsWithoutRef<typeof BaseDialog.Description>) {
  return (
    <BaseDialog.Description
      className={cn("text-xs text-muted-foreground", className)}
      {...props}
    />
  );
}

export { Sheet, SheetTrigger, SheetClose, SheetContent, SheetHeader, SheetTitle, SheetDescription };
