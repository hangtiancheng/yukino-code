import { COORDINATOR_ALLOWED_TOOLS } from "@/teams/constants.js";
import type { TeamManager } from "@/teams/index.js";

export function isCoordinatorTool(name: string): boolean {
  return COORDINATOR_ALLOWED_TOOLS.has(name);
}

export function coordinatorToolFilter(
  manager: Pick<TeamManager, "coordinatorActive">,
  allow?: ((name: string) => boolean) | null,
): (name: string) => boolean {
  return (name) =>
    (!manager.coordinatorActive || isCoordinatorTool(name)) &&
    (allow?.(name) ?? true);
}
