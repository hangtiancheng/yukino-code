export const applicationActions = {
  newSession: { label: "New session", key: "N" },
  openProject: { label: "Open project…", key: "O" },
  saveFile: { label: "Save file", key: "S" },
  commandCenter: { label: "Command center", key: "K" },
  toggleSidebar: { label: "Toggle session sidebar", key: "B" },
  toggleWorkspace: { label: "Toggle workspace", key: "J" },
  openMonitor: { label: "Mini monitor", key: "U" },
  openWorkbench: { label: "Agent workbench", key: null },
  settings: { label: "Settings…", key: "," },
} as const;

export type ApplicationAction = keyof typeof applicationActions;
export type ApplicationActionAvailability = Record<ApplicationAction, boolean>;

export const applicationActionIds = Object.keys(
  applicationActions,
) as ApplicationAction[];

export function getApplicationShortcut(
  key: string,
  modifiers: { meta: boolean; control: boolean; alt: boolean; shift: boolean },
  mac: boolean,
): ApplicationAction | undefined {
  const { meta, control, alt, shift } = modifiers;
  if (alt || shift || !(mac ? meta && !control : control && !meta)) {
    return;
  }
  const normalized = key.toUpperCase();
  return applicationActionIds.find(
    (action) => applicationActions[action].key === normalized,
  );
}
