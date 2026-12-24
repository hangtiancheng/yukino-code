package expo.modules.yukino

import android.os.Build
import java.io.File
import java.io.IOException
import java.util.concurrent.TimeUnit
import kotlin.concurrent.thread
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CompletableDeferred
import kotlinx.coroutines.withTimeoutOrNull

private val invite = Regex("""Remote server listening at (http://127\.0\.0\.1:\d+/#token=[\w-]+)""")

internal class HarnessProcess {
  private var child: Process? = null
  private var destroyed = false

  suspend fun start(binary: File, home: File, cache: File, dns: String): String {
    check(binary.canExecute()) { "Yukino executable missing for this device ABI" }
    val workspace = home.resolve("workspace")
    check(workspace.mkdirs() || workspace.isDirectory) { "Could not create the local workspace" }

    val builder = ProcessBuilder(binary.absolutePath, "--remote", "127.0.0.1:0")
      .directory(workspace)
      .redirectErrorStream(true)
    builder.environment().apply {
      put("HOME", home.absolutePath)
      put("TMPDIR", cache.absolutePath)
      put("YUKINO_MOBILE", "1")
      put("YUKINO_DNS", dns)
    }

    val process = synchronized(this) {
      check(!destroyed) { "Workspace closed" }
      stop()
      try {
        builder.start().also { child = it }
      } catch (error: IOException) {
        throw IllegalStateException("Could not launch Yukino", error)
      }
    }

    val link = try {
      awaitInvite(process)
    } catch (error: Exception) {
      synchronized(this) {
        if (child === process) stop()
      }
      if (error is CancellationException) throw error
      throw IllegalStateException("Yukino startup failed", error)
    }
    synchronized(this) {
      check(child === process) { "Workspace closed" }
    }
    return link
  }

  private suspend fun awaitInvite(process: Process): String {
    val ready = CompletableDeferred<String>()
    thread(isDaemon = true, name = "yukino-output") {
      try {
        // Keep draining output after startup so a full pipe cannot block the agent.
        process.inputStream.bufferedReader().useLines { lines ->
          for (line in lines) {
            if (ready.isCompleted) continue
            val match = invite.matchEntire(line) ?: continue
            ready.complete(match.groupValues[1])
          }
        }
        ready.completeExceptionally(IllegalStateException("Yukino exited before startup"))
      } catch (error: IOException) {
        ready.completeExceptionally(error)
      }
    }
    return withTimeoutOrNull(20_000) { ready.await() } ?: error("Yukino startup timed out")
  }

  @Synchronized
  fun stop() {
    val process = child ?: return
    child = null
    process.destroy()
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.O) return
    try {
      if (!process.waitFor(3, TimeUnit.SECONDS)) process.destroyForcibly()
    } catch (_: InterruptedException) {
      process.destroyForcibly()
      Thread.currentThread().interrupt()
    }
  }

  @Synchronized
  fun destroy() {
    destroyed = true
    child?.destroy()
    child = null
  }
}
