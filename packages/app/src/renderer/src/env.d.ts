/// <reference types="vite/client" />

import type { YukinoApi } from "@shared/ipc-types";

declare global {
  interface Window {
    electronApi: YukinoApi;
  }
}
