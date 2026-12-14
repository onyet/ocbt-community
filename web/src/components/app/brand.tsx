import { GraduationCap } from "lucide-react";

export function Brand() {
  return (
    <div className="brand">
      <span className="brand-icon">
        <GraduationCap size={24} />
      </span>
      <span>
        ocbt<span className="brand-subtitle">COMMUNITY</span>
      </span>
    </div>
  );
}
