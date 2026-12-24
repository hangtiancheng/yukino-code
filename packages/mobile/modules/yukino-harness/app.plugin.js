import plugins from "expo/config-plugins";

const { withGradleProperties, withAndroidManifest } = plugins;

export default function withHarness(config) {
  withAndroidManifest(config, (mod) => {
    mod.modResults.manifest.application[0].$["android:usesCleartextTraffic"] =
      "true";
    return mod;
  });
  return withGradleProperties(config, (mod) => {
    const props = {
      "expo.useLegacyPackaging": "true",
      "android.packagingOptions.doNotStrip": "**/libyukino.so",
    };
    mod.modResults = mod.modResults.filter((item) => !(item.key in props));
    for (const [key, value] of Object.entries(props))
      mod.modResults.push({ type: "property", key, value });
    return mod;
  });
}
