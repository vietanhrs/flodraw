import { Badge } from "@flodesk/grain";

export const StatusPill = ({ isActive }: { isActive: boolean }) => (
  <Badge variant={isActive ? "success" : "neutral"}>
    {isActive ? "Active" : "Inactive"}
  </Badge>
);
