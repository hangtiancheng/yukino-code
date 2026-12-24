import type { WorkbenchPage } from "@shared/workspace-types";
import {
  ActivityIcon,
  BotIcon,
  BoxesIcon,
  GitBranchIcon,
  HistoryIcon,
  LayersIcon,
  ListChecksIcon,
  PanelTopIcon,
  SparklesIcon,
  WorkflowIcon,
} from "lucide-react";

export const workbenchPages = [
  { id: "overview", icon: PanelTopIcon },
  { id: "tasks", icon: ListChecksIcon },
  { id: "agents", icon: BotIcon },
  { id: "workflows", icon: WorkflowIcon },
  { id: "session", icon: GitBranchIcon },
  { id: "controls", icon: ActivityIcon },
  { id: "mcp", icon: BoxesIcon },
  { id: "capabilities", icon: SparklesIcon },
  { id: "context", icon: LayersIcon },
  { id: "history", icon: HistoryIcon },
] as const satisfies readonly {
  id: WorkbenchPage;
  icon: typeof ActivityIcon;
}[];
