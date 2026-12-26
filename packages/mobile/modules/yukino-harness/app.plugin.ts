import { withAndroidManifest, withGradleProperties } from "expo/config-plugins";
import type { ConfigPlugin } from "expo/config-plugins";

const withHarness: ConfigPlugin = (config) => {
  withAndroidManifest(config, (mod) => {
    const application = mod.modResults.manifest.application?.[0];
    if (application) {
      application.$["android:usesCleartextTraffic"] = "true";
    }
    return mod;
  });
  return withGradleProperties(config, (mod) => {
    const props = {
      "expo.useLegacyPackaging": "true",
      "android.packagingOptions.doNotStrip": "**/libyukino.so",
    };
    mod.modResults = mod.modResults.filter(
      (item) => item.type !== "property" || !(item.key in props),
    );
    for (const [key, value] of Object.entries(props)) {
      mod.modResults.push({ type: "property", key, value });
    }
    return mod;
  });
};

export default withHarness;
