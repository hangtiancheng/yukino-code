import { i18n } from "@shared/i18n";
import type { RuntimeAction } from "@shared/workspace-types";
import type { AgentRuntime } from "@yukino.js/yukino/bootstrap";

interface RuntimeControls {
  assertIdle: () => void;
  reloadMcp: () => Promise<void>;
  reloadSkills: () => Promise<void>;
  setSandbox: (mode: "auto" | "manual" | "off") => Promise<void>;
}

interface RuntimeActionHandle {
  backgroundTaskManager: Pick<AgentRuntime["backgroundTaskManager"], "stop">;
  teamManager: {
    get: (
      name: string,
    ) =>
      | Pick<
          NonNullable<ReturnType<AgentRuntime["teamManager"]["get"]>>,
          "stopMember"
        >
      | undefined;
  };
  goalManager?: {
    get: () => Pick<
      NonNullable<ReturnType<NonNullable<AgentRuntime["goalManager"]>["get"]>>,
      "status"
    > | null;
    transition: NonNullable<AgentRuntime["goalManager"]>["transition"];
    clear: NonNullable<AgentRuntime["goalManager"]>["clear"];
  };
}

export async function applyRuntimeAction(
  handle: RuntimeActionHandle,
  action: RuntimeAction,
  controls: RuntimeControls,
): Promise<void> {
  switch (action.type) {
    case "stop_task":
      if (!handle.backgroundTaskManager.stop(action.id)) {
        throw new Error(i18n.t("errors.missingTask"));
      }
      return;
    case "stop_teammate": {
      const team = handle.teamManager.get(action.team);
      if (!team) {
        throw new Error(i18n.t("errors.missingTeam"));
      }
      await team.stopMember(action.name);
      return;
    }
    case "pause_goal":
      if (handle.goalManager?.get()?.status !== "active") {
        throw new Error(i18n.t("errors.noGoal"));
      }
      handle.goalManager.transition("paused");
      return;
    case "clear_goal":
      controls.assertIdle();
      handle.goalManager?.clear();
      return;
    case "reload_skills":
      controls.assertIdle();
      await controls.reloadSkills();
      return;
    case "reload_mcp":
      controls.assertIdle();
      await controls.reloadMcp();
      return;
    case "sandbox":
      controls.assertIdle();
      if (!["auto", "manual", "off"].includes(action.mode)) {
        throw new Error(i18n.t("errors.sandboxMode"));
      }
      await controls.setSandbox(action.mode);
      return;
    default:
      throw new Error(i18n.t("errors.workbenchAction"));
  }
}
