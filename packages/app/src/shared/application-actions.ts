export const applicationActions = {
  newSession: { key: "N" },
  openProject: { key: "O" },
  saveFile: { key: "S" },
  commandCenter: { key: "K" },
  toggleSidebar: { key: "B" },
  toggleWorkspace: { key: "J" },
  openMonitor: { key: "U" },
  openWorkbench: { key: null },
  settings: { key: "," },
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
