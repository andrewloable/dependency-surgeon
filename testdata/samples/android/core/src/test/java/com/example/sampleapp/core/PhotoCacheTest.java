package com.example.sampleapp.core;

import static org.junit.Assert.assertArrayEquals;
import static org.junit.Assert.assertNull;

import java.io.File;
import org.junit.Rule;
import org.junit.Test;
import org.junit.rules.TemporaryFolder;

public class PhotoCacheTest {
    @Rule public final TemporaryFolder folder = new TemporaryFolder();

    @Test
    public void keepsPhotosAfterItWasClosed() throws Exception {
        File files = folder.newFolder();
        try (PhotoCache cache = new PhotoCache(files, 1_000)) {
            assertNull(cache.get("a"));
            cache.put("a", new byte[] {1, 2});
        }
        try (PhotoCache cache = new PhotoCache(files, 1_000)) {
            assertArrayEquals(new byte[] {1, 2}, cache.get("a"));
        }
    }

    @Test
    public void dropsTheOldestPhotoWhenFull() throws Exception {
        File files = folder.newFolder();
        try (PhotoCache cache = new PhotoCache(files, 100)) {
            cache.put("a", new byte[60]);
            cache.put("b", new byte[60]);
        }
        try (PhotoCache cache = new PhotoCache(files, 100)) {
            assertNull(cache.get("a"));
            assertArrayEquals(new byte[60], cache.get("b"));
        }
    }
}
