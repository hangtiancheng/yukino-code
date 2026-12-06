export const PLANS_DIR_NAME = "plans";
export const PLAN_FILE_EXTENSION = ".md";
export const PLAN_PATH_OUTSIDE_STORAGE_MESSAGE =
  "current plan path is outside plan storage";
export const PLAN_APPROVAL_OPTIONS = [
  { choice: "manual", label: "Approve with edit confirmations" },
  { choice: "yolo", label: "Approve without confirmations" },
  { choice: "feedback", label: "Request changes" },
  { choice: "defer", label: "Keep planning" },
] as const;
export const PLAN_APPROVAL_DEFERRED =
  "Plan approval dismissed. Planning mode is still active.";
