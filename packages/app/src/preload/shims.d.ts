import type { YukinoApi } from "@shared/ipc-types";

declare global {
  interface Window {
    api: YukinoApi;
  }
}
