export const sessionStatuses = {
  ready: { label: "connection.ready", dot: "bg-success" },
  opening: {
    label: "connection.opening",
    dot: "animate-status-pulse bg-primary",
  },
  working: {
    label: "connection.working",
    dot: "animate-status-pulse bg-primary",
  },
  awaiting: { label: "connection.awaiting", dot: "bg-warning" },
  disconnected: { label: "common.disconnected", dot: "bg-warning" },
} as const;
