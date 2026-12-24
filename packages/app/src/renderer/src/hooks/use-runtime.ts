import { subscribeBridgeEvents } from "@renderer/lib/bridge-events";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect } from "react";

export function useRuntime(
  sessionId: string | null,
  streaming: boolean,
  workbenchOpen: boolean,
) {
  const client = useQueryClient();
  useEffect(() => {
    let timer: ReturnType<typeof setTimeout> | undefined;
    const off = subscribeBridgeEvents((event) => {
      switch (event.type) {
        case "tool_result":
        case "run_state":
        case "session_changed":
        case "init_state":
        case "subagent":
        case "runtime_changed":
          timer ??= setTimeout(() => {
            timer = undefined;
            void client.invalidateQueries({ queryKey: ["runtime"] });
            void client.invalidateQueries({ queryKey: ["agent-state"] });
          }, 150);
      }
    });
    return () => {
      off();
      clearTimeout(timer);
    };
  }, [client]);

  const { data: overview } = useQuery({
    queryKey: ["runtime", "overview", sessionId],
    queryFn: () => window.electronApi.getRuntimeOverview(),
    enabled: sessionId !== null,
    staleTime: Infinity,
    refetchOnWindowFocus: "always",
    notifyOnChangeProps: ["data"],
  });
  const workbench = useQuery({
    queryKey: ["runtime", "workbench", sessionId],
    queryFn: () => window.electronApi.getRuntime(),
    enabled: sessionId !== null && workbenchOpen,
    refetchInterval: workbenchOpen ? (streaming ? 2000 : 5000) : false,
  });
  return { overview, ...workbench };
}
