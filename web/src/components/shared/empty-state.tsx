import type { ReactNode } from "react";
import { SearchX, type LucideIcon } from "lucide-react";

type Props = {
  icon: LucideIcon;
  title: string;
  /** Say why the list is empty and what the user can do about it. */
  children?: ReactNode;
  /** Primary next step, usually a button. */
  action?: ReactNode;
  /** "filtered" = data exists but nothing matches the current search or filters. */
  variant?: "empty" | "filtered";
  compact?: boolean;
};

export function EmptyState({
  icon,
  title,
  children,
  action,
  variant = "empty",
  compact,
}: Props) {
  const Icon = variant === "filtered" ? SearchX : icon;
  return (
    <div
      className={`school-empty${variant === "filtered" ? " school-empty-filtered" : ""}${compact ? " school-empty-compact" : ""}`}
      data-empty-state
    >
      <Icon size={compact ? 22 : 28} aria-hidden="true" />
      <strong>{title}</strong>
      {children && <p>{children}</p>}
      {action}
    </div>
  );
}
