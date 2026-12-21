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
