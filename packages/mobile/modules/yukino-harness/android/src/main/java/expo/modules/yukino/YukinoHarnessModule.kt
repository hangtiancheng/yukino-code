package expo.modules.yukino

import android.net.ConnectivityManager
import android.os.Build
import android.os.Process
import expo.modules.kotlin.functions.Coroutine
import expo.modules.kotlin.modules.Module
import expo.modules.kotlin.modules.ModuleDefinition
import java.io.File

class YukinoHarnessModule : Module() {
  private val harness = HarnessProcess()

  override fun definition() = ModuleDefinition {
    Name("YukinoHarness")

    Constant("available") {
      Process.is64Bit() && Build.SUPPORTED_64_BIT_ABIS.firstOrNull() == "arm64-v8a"
    }

    AsyncFunction("start") Coroutine { ->
      val context = appContext.applicationContext
      val manager = context.getSystemService(ConnectivityManager::class.java)
      val links = manager?.activeNetwork?.let { manager.getLinkProperties(it) }
      harness.start(
        binary = File(context.applicationInfo.nativeLibraryDir, "libyukino.so"),
        home = context.noBackupFilesDir.resolve("yukino"),
        cache = context.cacheDir,
        dns = links?.dnsServers.orEmpty().joinToString(" ") { it.hostAddress.orEmpty() }
      )
    }

    AsyncFunction("stop") { harness.stop() }
    OnDestroy { harness.destroy() }
  }
}
