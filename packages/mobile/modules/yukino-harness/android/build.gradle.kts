import com.android.build.api.dsl.LibraryExtension

plugins {
  id("com.android.library")
  id("expo-module-gradle-plugin")
}

group = "expo.modules.yukino"
version = "0.1.0"

extensions.configure<LibraryExtension> {
  namespace = "expo.modules.yukino"
  packaging.jniLibs.keepDebugSymbols += "**/libyukino.so"

  for (variant in listOf("debug", "release")) {
    // AGP 9 requires static JNI directories. Generate only the requested variant.
    sourceSets[variant].jniLibs.directories += "build/generated/jniLibs/$variant"
    val suffix = variant.replaceFirstChar { it.uppercase() }
    val buildHarness = tasks.register<Exec>("buildYukino${suffix}Harness") {
      workingDir("../../..")
      commandLine("node", "scripts/build-harness.mjs", variant)
    }
    tasks.matching { it.name == "pre${suffix}Build" }.configureEach {
      dependsOn(buildHarness)
    }
  }
}

dependencies {
  testImplementation("junit:junit:4.13.2")
}
