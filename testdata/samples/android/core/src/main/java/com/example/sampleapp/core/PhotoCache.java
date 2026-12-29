package com.example.sampleapp.core;

import com.jakewharton.disklrucache.DiskLruCache;
import java.io.ByteArrayOutputStream;
import java.io.Closeable;
import java.io.File;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.Locale;

/** Keeps the photos that were used last on the disk. */
public final class PhotoCache implements Closeable {
    private static final int VERSION = 1;
    private final DiskLruCache cache;

    public PhotoCache(File folder, long maxBytes) throws IOException {
        cache = DiskLruCache.open(folder, VERSION, 1, maxBytes);
    }

    /** The bytes that belong to the address, or null. */
    public byte[] get(String url) throws IOException {
        try (DiskLruCache.Snapshot snapshot = cache.get(key(url))) {
            return snapshot == null ? null : readAll(snapshot.getInputStream(0));
        }
    }

    public void put(String url, byte[] bytes) throws IOException {
        DiskLruCache.Editor editor = cache.edit(key(url));
        if (editor == null) {
            return; // another thread writes the same photo
        }
        try (OutputStream out = editor.newOutputStream(0)) {
            out.write(bytes);
        } catch (IOException e) {
            editor.abort();
            throw e;
        }
        editor.commit();
    }

    @Override
    public void close() throws IOException {
        cache.close();
    }

    private static String key(String url) {
        try {
            byte[] hash = MessageDigest.getInstance("SHA-256").digest(url.getBytes(StandardCharsets.UTF_8));
            StringBuilder text = new StringBuilder();
            for (int i = 0; i < 16; i++) {
                text.append(String.format(Locale.ROOT, "%02x", hash[i]));
            }
            return text.toString();
        } catch (NoSuchAlgorithmException e) {
            throw new IllegalStateException(e);
        }
    }

    private static byte[] readAll(InputStream in) throws IOException {
        ByteArrayOutputStream out = new ByteArrayOutputStream();
        byte[] buffer = new byte[8192];
        for (int n = in.read(buffer); n >= 0; n = in.read(buffer)) {
            out.write(buffer, 0, n);
        }
        return out.toByteArray();
    }
}
