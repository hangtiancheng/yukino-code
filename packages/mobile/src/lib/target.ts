import { requireOptionalNativeModule } from "expo";
import { PermissionsAndroid, Platform } from "react-native";
import { create } from "zustand";

import { InviteError, type Endpoint } from "./endpoint";

export const harness =
  process.env.EXPO_OS === "android"
    ? requireOptionalNativeModule<{
        available: boolean;
        start(): Promise<string>;
        stop(): Promise<void>;
      }>("YukinoHarness")
    : null;

export type Target = { kind: "cloud"; endpoint: Endpoint } | { kind: "local" };
export const useTarget = create<{ target: Target | null }>(() => ({
  target: null,
}));

export async function checkNetwork(endpoint: Endpoint) {
  if (endpoint.lan && Platform.OS === "android" && Platform.Version >= 37) {
    const result = await PermissionsAndroid.request(
      PermissionsAndroid.PERMISSIONS.ACCESS_LOCAL_NETWORK,
    );
    if (result !== PermissionsAndroid.RESULTS.GRANTED)
      throw new InviteError("networkPermission");
  }
}
