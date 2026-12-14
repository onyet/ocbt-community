import {
  BookMarked,
  ClipboardList,
  Clock,
  Compass,
  DoorOpen,
  Landmark,
  Layers3,
  type LucideIcon,
  School,
} from "lucide-react";

/** Sidebar icon for each master data kind. */
export const masterKindIcons: Record<string, LucideIcon> = {
  class: School,
  level: Layers3,
  subject: BookMarked,
  major: Compass,
  room: DoorOpen,
  "school-session": Clock,
  "exam-type": ClipboardList,
  religion: Landmark,
};
