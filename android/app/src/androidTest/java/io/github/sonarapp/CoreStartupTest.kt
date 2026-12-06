package io.github.sonarapp

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import mobile.Mobile
import org.json.JSONArray
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import java.nio.file.Files

@RunWith(AndroidJUnit4::class)
class CoreStartupTest {
    @Test
    fun initializesDatabaseAndReopensDeviceIdentity() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val directory = Files.createTempDirectory(context.cacheDir.toPath(), "sonar-core-").toFile()
        try {
            val first = Mobile.newClient(directory.absolutePath)
            val fingerprint = try {
                assertEquals(1, JSONArray(first.listHostsJSON()).length())
                first.deviceFingerprint().also { assertEquals(64, it.length) }
            } finally {
                first.close()
            }
            val reopened = Mobile.newClient(directory.absolutePath)
            try {
                assertEquals(fingerprint, reopened.deviceFingerprint())
                assertEquals(1, JSONArray(reopened.listHostsJSON()).length())
            } finally {
                reopened.close()
            }
        } finally {
            directory.deleteRecursively()
        }
    }
}
