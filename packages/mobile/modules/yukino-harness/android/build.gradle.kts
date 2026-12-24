import com.android.build.api.dsl.LibraryExtension

plugins {
  id("com.android.library")
  id("expo-module-gradle-plugin")
}

group = "expo.modules.yukino"
version = "0.1.0"

extensions.configure<LibraryExtension> {
  namespace = "expo.modules.yukino"
  // AGP 9 requires a static directory here. preBuild orders the generator.
  sourceSets["main"].jniLibs.directories += "build/generated/jniLibs"
}

val buildHarness = tasks.register<Exec>("buildYukinoHarness") {
  workingDir("../../..")
  commandLine("node", "scripts/build-harness.mjs")
}

tasks.named("preBuild") {
  dependsOn(buildHarness)
}

dependencies {
  testImplementation("junit:junit:4.13.2")
}
