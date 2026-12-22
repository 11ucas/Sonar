package io.github.sonarapp

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MediaLibraryTest {
    private fun row(
        id: Long,
        name: String,
        relativePath: String = "DCIM/Camera/",
        volume: String = "external_primary",
        size: Long = 10,
        modifiedMs: Long = 1_700_000_000_000,
        mime: String = "image/jpeg",
    ) = MediaRow(id, volume, name, relativePath, size, modifiedMs, mime)

    @Test
    fun normalizesRelativeMediaDirectories() {
        assertEquals(listOf("DCIM", "Camera"), mediaRelativeSegments("DCIM/Camera/"))
        assertEquals(emptyList<String>(), mediaRelativeSegments(""))
        assertEquals(emptyList<String>(), mediaRelativeSegments("/"))
        assertNull(mediaRelativeSegments("../secret"))
        assertNull(mediaRelativeSegments("DCIM//Camera"))
        assertNull(mediaRelativeSegments("DCIM\\Camera"))
    }

    @Test
    fun mapsOnlyExactVirtualRootsAndDescendants() {
        assertEquals(MediaKind.Photos, mediaKindForPath("/Photos"))
        assertEquals(MediaKind.Photos, mediaKindForPath("/Photos/DCIM/Camera/a.jpg"))
        assertEquals(MediaKind.Videos, mediaKindForPath("/Videos/a.mp4"))
        assertEquals(MediaKind.Audio, mediaKindForPath("/Audio/a.mp3"))
        assertNull(mediaKindForPath("/PhotosArchive/a.jpg"))
        assertNull(mediaKindForPath("/Shared/Photos/a.jpg"))
    }

    @Test
    fun reservedRootNamesAreCaseInsensitive() {
        assertTrue(isReservedMediaRootName("Photos"))
        assertTrue(isReservedMediaRootName(" videos "))
        assertTrue(isReservedMediaRootName("AUDIO"))
        assertFalse(isReservedMediaRootName("Pictures"))
    }

    @Test
    fun buildsNestedTreeAndDeduplicatesNamesAcrossVolumes() {
        val snapshot = buildMediaSnapshot(
            MediaKind.Photos.root,
            listOf(
                row(1, "IMG_1.jpg"),
                row(2, "IMG_1.jpg", volume = "1234-5678"),
                row(3, "cover.png", relativePath = "", mime = "image/png"),
                row(4, "bad/name.jpg"),
                row(5, ".hidden.jpg", relativePath = ""),
            ),
        )

        val rootEntries = snapshot.entriesByDir["/Photos"].orEmpty()
        assertEquals(listOf("DCIM", ".hidden.jpg", "cover.png"), rootEntries.map { it.name })
        assertNotNull(snapshot.entriesByPath["/Photos/DCIM/Camera"])
        assertTrue(snapshot.entriesByPath["/Photos/DCIM/Camera"]!!.directory)

        val camera = snapshot.entriesByDir["/Photos/DCIM/Camera"].orEmpty()
        assertEquals(listOf("IMG_1 (2).jpg", "IMG_1.jpg"), camera.map { it.name })
        assertEquals(MediaRef("external_primary", 1), snapshot.files["/Photos/DCIM/Camera/IMG_1.jpg"])
        assertEquals(MediaRef("1234-5678", 2), snapshot.files["/Photos/DCIM/Camera/IMG_1 (2).jpg"])
        assertEquals(MediaRef("external_primary", 3), snapshot.files["/Photos/cover.png"])
        assertEquals(MediaRef("external_primary", 5), snapshot.files["/Photos/.hidden.jpg"])
        assertNull(snapshot.files["/Photos/bad/name.jpg"])
    }

    @Test
    fun resolvesDirectoryAndFileCollisionsAndSortsDirectoriesFirst() {
        val snapshot = buildMediaSnapshot(
            MediaKind.Videos.root,
            listOf(
                row(1, "Album", relativePath = "", mime = "video/mp4"),
                row(2, "clip.mp4", relativePath = "Album", mime = "video/mp4"),
                row(3, "b.mp4", relativePath = "", mime = "video/mp4"),
                row(4, "A.mp4", relativePath = "", mime = "video/mp4"),
            ),
        )

        val root = snapshot.entriesByDir["/Videos"].orEmpty()
        assertEquals(listOf("Album (2)", "A.mp4", "Album", "b.mp4"), root.map { it.name })
        assertEquals(listOf("clip.mp4"), snapshot.entriesByDir["/Videos/Album (2)"].orEmpty().map { it.name })
        assertEquals(MediaRef("external_primary", 2), snapshot.files["/Videos/Album (2)/clip.mp4"])
        assertEquals(MediaRef("external_primary", 1), snapshot.files["/Videos/Album"])
    }

    @Test
    fun uniqueNamesKeepExtensionsAndNumbers() {
        assertEquals("a.jpg", uniqueMediaName("a.jpg", emptySet()))
        assertEquals("a (2).jpg", uniqueMediaName("a.jpg", setOf("a.jpg")))
        assertEquals("a (3).jpg", uniqueMediaName("a.jpg", setOf("a.jpg", "a (2).jpg")))
        assertEquals("README (2)", uniqueMediaName("README", setOf("README")))
        assertEquals(".config (2).json", uniqueMediaName(".config.json", setOf(".config.json")))
    }
}
