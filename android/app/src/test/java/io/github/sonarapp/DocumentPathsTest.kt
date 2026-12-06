package io.github.sonarapp

import org.junit.Assert.*
import org.junit.Test

class DocumentPathsTest {
    @Test
    fun forbidsPathTraversalAndKeepsUnicodeNames() {
        for (name in listOf("", ".", "..", "one/two", "one\\two", "a\u0000b")) {
            assertFalse(name, validName(name))
        }
        assertEquals("/照片/雪山.jpg", childPath("/照片", "雪山.jpg"))
        assertEquals("/", parentPath("/照片"))
    }

    @Test
    fun detectsNestedSharesByPathSegmentAndVolume() {
        assertTrue(overlappingTrees("primary:Photos", "primary:Photos/2026"))
        assertTrue(overlappingTrees("primary:PHOTOS", "primary:Photos"))
        assertFalse(overlappingTrees("primary:Photo", "primary:Photos"))
        assertFalse(overlappingTrees("primary:Photos", "external:Photos"))
    }
}
