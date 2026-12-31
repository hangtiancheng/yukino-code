package expo.modules.yukino

import java.io.File
import kotlinx.coroutines.CoroutineStart
import kotlinx.coroutines.async
import kotlinx.coroutines.runBlocking
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class HarnessProcessTest {
  @get:Rule val temp = TemporaryFolder()
  private val harness = HarnessProcess()
  private val link = "http://127.0.0.1:12345/#token=abc-_123"

  @After
  fun cleanUp() = harness.destroy()

  private fun executable(script: String) = temp.newFile().apply {
    writeText("#!/bin/sh\nset -eu\n$script\n")
    check(setExecutable(true))
  }

  private suspend fun start(binary: File) =
    harness.start(binary, temp.root.resolve("home"), temp.root, "1.1.1.1 ::1")

  @Test(timeout = 5_000)
  fun startsInWorkspaceAndAcceptsOnlyTheLoopbackInvite() = runBlocking {
    val binary = executable("""
      test "$*" = "--remote 127.0.0.1:0"
      test . -ef "${'$'}HOME/workspace"
      test "${'$'}TMPDIR" = "${temp.root}"
      test "${'$'}YUKINO_MOBILE" = 1
      test "${'$'}YUKINO_DNS" = "1.1.1.1 ::1"
      echo "Remote server listening at http://192.168.1.1:12345/#token=other"
      echo "Remote server listening at $link" >&2
      exec cat
    """.trimIndent())
    assertEquals(link, start(binary))
    harness.stop()
    assertEquals(link, start(binary))
  }

  @Test(timeout = 5_000)
  fun replacingPendingStartupDoesNotStopTheNewProcess() = runBlocking {
    val first = async(start = CoroutineStart.UNDISPATCHED) {
      runCatching { start(executable("exec cat")) }
    }
    val next = executable("echo 'Remote server listening at $link'\nexec cat")
    assertEquals(link, start(next))
    assertTrue(first.await().isFailure)
  }

  @Test(timeout = 5_000)
  fun destroyCancelsPendingStartupAndPreventsRelaunch() = runBlocking {
    val binary = executable("exec cat")
    val pending = async(start = CoroutineStart.UNDISPATCHED) {
      runCatching { start(binary) }
    }
    harness.destroy()
    assertTrue(pending.await().isFailure)
    assertEquals("Workspace closed", runCatching { start(binary) }.exceptionOrNull()?.message)
  }
}
