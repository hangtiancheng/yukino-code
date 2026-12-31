/// <reference types="vite/client" />

import type { YukinoApi } from "@shared/ipc-types";
import type { MonitorApi } from "@shared/monitor";

declare global {
  interface Window {
    monitorApi?: MonitorApi;
    electronApi: YukinoApi;
  }
}
