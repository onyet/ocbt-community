import { useEffect, useRef, type ReactNode } from "react";
import { X } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

export function FormDialog({
  open,
  title,
  onClose,
  children,
  wide = false,
}: {
  open: boolean;
  title: string;
  onClose: () => void;
  children: ReactNode;
  wide?: boolean;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    if (open) ref.current?.showModal();
    else ref.current?.close();
  }, [open]);
  return (
    <dialog
      ref={ref}
      className={`student-dialog${wide ? " schedule-dialog" : ""}`}
      aria-label={title}
      onCancel={onClose}
    >
      <Card>
        <CardHeader>
          <div className="dialog-heading">
            <CardTitle>{title}</CardTitle>
            <Button
              type="button"
              variant="ghost"
              aria-label="Tutup dialog"
              onClick={onClose}
            >
              <X />
            </Button>
          </div>
        </CardHeader>
        <CardContent>{children}</CardContent>
      </Card>
    </dialog>
  );
}
