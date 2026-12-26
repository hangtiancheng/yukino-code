import path from "node:path";
import { fileURLToPath } from "node:url";
import metro from "expo/metro-config";
import { withNativeWind } from "nativewind/dist/metro/index.js";

const config = metro.getDefaultConfig(import.meta.dirname);
const shared = path.resolve(import.meta.dirname, "../yukino/src");
export default withNativeWind(
  {
    ...config,
    resolver: {
      ...config.resolver,
      resolveRequest: (context, name, platform) => {
        // The shared browser sources use Node ESM extensions and their own React install.
        if (name.startsWith("@/") || name.startsWith("#/")) {
          name = path.join(
            shared,
            name.startsWith("#") ? "remote/browser/src" : "",
            name.slice(2).replace(/\.js$/, ""),
          );
        }
        if (
          context.originModulePath.startsWith(shared + path.sep) &&
          name.startsWith(".")
        ) {
          name = name.replace(/\.js$/, "");
        }
        if (
          name === "react" ||
          name.startsWith("react/") ||
          name === "react-dom" ||
          name.startsWith("react-dom/")
        ) {
          name = fileURLToPath(import.meta.resolve(name));
        }
        return context.resolveRequest(context, name, platform);
      },
    },
  },
  // @ts-expect-error NativeWind 4.2.7 types getCSSForPlatform as required but supplies it internally.
  {
    input: "./src/global.css",
    inlineRem: 16,
    disableTypeScriptGeneration: true,
  },
);
