package io.github.sonarapp

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class MobileLogicTest {
    @Test
    fun classifiesScannedQrKinds() {
        assertEquals(QrKind.Pairing, qrKindFor("https://connect.mysonar.app/p/abcdefghijklmnop#claim=x&pk=y"))
        assertEquals(QrKind.ComputerInvite, qrKindFor("https://connect.mysonar.app/c/abcdefghijklmnop#invite=x&fp=y"))
        assertEquals(QrKind.Other, qrKindFor("https://example.com/hello"))
        assertEquals(QrKind.Other, qrKindFor("http://example.com/p/abcdefghijklmnop"))
        assertEquals(QrKind.Other, qrKindFor("not a url"))
    }

    @Test
    fun defaultsToCurrentlySharedFoldersOrAllAllowed() {
        val choices = listOf(
            FolderChoice("a", allowed = true, shared = true),
            FolderChoice("b", allowed = true, shared = false),
            FolderChoice("c", allowed = false, shared = false),
        )
        assertEquals(setOf("a"), defaultFolderSelection(choices))
        val fresh = listOf(
            FolderChoice("a", allowed = true, shared = false),
            FolderChoice("b", allowed = true, shared = false),
            FolderChoice("c", allowed = false, shared = false),
        )
        assertEquals(setOf("a", "b"), defaultFolderSelection(fresh))
        assertTrue(defaultFolderSelection(emptyList()).isEmpty())
    }

    @Test
    fun folderAliasValidationDistinguishesUnchangedFromInvalid() {
        val unchanged = validateFolderAlias("Documents", "Documents")
        assertEquals("Documents", unchanged.trimmed)
        assertFalse(unchanged.valid)
        assertTrue(unchanged.message == null)

        val spacedUnchanged = validateFolderAlias("  Documents  ", "Documents")
        assertFalse(spacedUnchanged.valid)
        assertTrue(spacedUnchanged.message == null)

        val valid = validateFolderAlias("Docs", "Documents")
        assertTrue(valid.valid)
        assertTrue(valid.message == null)

        val empty = validateFolderAlias("   ", "Documents")
        assertFalse(empty.valid)
        assertTrue(empty.message!!.contains("不能为空"))

        val slash = validateFolderAlias("a/b", "Documents")
        assertFalse(slash.valid)
        assertTrue(slash.message!!.contains("/"))

        for (reserved in listOf("Photos", "videos", "AUDIO")) {
            val result = validateFolderAlias(reserved, "Documents")
            assertFalse(result.valid)
            assertTrue(result.message!!.contains("保留"))
        }
    }

    @Test
    fun resumesSharingOnlyWhenTheUserStillExpectsIt() {
        // The saved intent is the whole point: a foreground service never
        // survives the process, so an idle phone must come back online when the
        // app is reopened instead of forcing a new QR scan.
        assertTrue(shouldResumeSharing(intent = true, running = false, hasShareableContent = true))
        assertFalse(shouldResumeSharing(intent = false, running = false, hasShareableContent = true))
        assertFalse(shouldResumeSharing(intent = true, running = true, hasShareableContent = true))
        assertFalse(shouldResumeSharing(intent = true, running = false, hasShareableContent = false))
    }

    @Test
    fun mapsPairingErrorsToFriendlyCopy() {
        assertTrue(friendlyPairingError("pairing session expired").contains("过期"))
        assertTrue(friendlyPairingError("relay HTTP 410: gone").contains("过期"))
        assertTrue(friendlyPairingError("relay HTTP 403: invalid claim token").contains("失效"))
        assertTrue(friendlyPairingError("dial tcp: connection refused").contains("网络"))
        assertTrue(friendlyPairingError("等待中转连接超时").contains("中转服务"))
        assertEquals("自定义错误", friendlyPairingError("自定义错误"))
        assertFalse(friendlyPairingError("").isEmpty())
    }
}
