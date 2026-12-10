// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

package rev.r8;

import java.io.ObjectStreamClass;
import java.lang.invoke.MethodHandles;
import java.net.InetSocketAddress;
import java.nio.channels.spi.SelectorProvider;
import java.nio.charset.Charset;
import java.security.KeyStore;
import java.sql.DriverManager;
import java.util.logging.LogManager;
import java.util.prefs.Preferences;
import javax.crypto.Cipher;
import javax.imageio.ImageIO;
import javax.net.ssl.SSLContext;
import javax.net.ssl.TrustManagerFactory;
import javax.sql.rowset.RowSetProvider;
import javax.xml.parsers.DocumentBuilderFactory;
import jdk.jfr.FlightRecorder;

/**
 * Direct calls that choose an implementation by name, or that earlier
 * rounds treated as the boundary of jdk_members. Each one is a JDK
 * member. The sweep should place every one in the primitives list or
 * in jdk_members.
 */
public class Surface {
    public Object charset() {
        return Charset.forName("UTF-8");
    }

    public Object ssl() throws Exception {
        return SSLContext.getInstance("TLS");
    }

    public Object drivers() {
        return DriverManager.getDrivers();
    }

    public Object store() throws Exception {
        return KeyStore.getInstance("PKCS12");
    }

    public Object cipher() throws Exception {
        return Cipher.getInstance("AES");
    }

    public Object image() {
        return ImageIO.getImageReadersByFormatName("png");
    }

    public Object selector() {
        return SelectorProvider.provider();
    }

    public Object prefs() {
        return Preferences.systemRoot();
    }

    public Object log() {
        return LogManager.getLogManager();
    }

    public Object streamClass() {
        return ObjectStreamClass.lookup(String.class);
    }

    public Object loader() {
        return Thread.currentThread().getContextClassLoader();
    }

    public Object document() {
        return DocumentBuilderFactory.newInstance();
    }

    public Object rowset() throws Exception {
        return RowSetProvider.newFactory();
    }

    public Object trust() throws Exception {
        return TrustManagerFactory.getInstance("PKIX");
    }

    public Object http() throws Exception {
        return com.sun.net.httpserver.HttpServer.create(new InetSocketAddress(0), 0);
    }

    public boolean flight() {
        return FlightRecorder.isInitialized();
    }

    public Object hidden(MethodHandles.Lookup lookup) throws Exception {
        return MethodHandles.privateLookupIn(String.class, lookup);
    }

    public Object stack() {
        return java.lang.StackWalker.getInstance();
    }
}
