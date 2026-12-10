package rev.r5;

import com.sun.net.httpserver.HttpServer;
import java.io.FileDescriptor;
import java.lang.reflect.Array;
import java.net.InetSocketAddress;
import java.net.URL;
import java.nio.charset.Charset;
import java.security.KeyFactory;
import java.security.MessageDigest;
import java.sql.DriverManager;
import java.util.function.Function;
import java.util.spi.ToolProvider;
import javax.crypto.Cipher;
import javax.xml.parsers.DocumentBuilderFactory;
import jdk.jfr.FlightRecorder;
import org.w3c.dom.Node;
import org.xml.sax.SAXException;
import org.xml.sax.XMLReader;
import org.xml.sax.helpers.XMLReaderFactory;

/**
 * Owners that are not the kept class: method references, arrays,
 * fields, and JDK packages outside java.lang.
 */
public class Refs {
    public interface Named {
        Class<?> load(String name) throws ClassNotFoundException;
    }

    public interface OnLoader {
        Class<?> load(Inherit.SubLoader loader, String name) throws ClassNotFoundException;
    }

    public interface BoundLoader {
        Class<?> load(String name) throws ClassNotFoundException;
    }

    public Named classRef() {
        return Class::forName;
    }

    public Function<String, Charset> charsetRef() {
        return Charset::forName;
    }

    public OnLoader loaderUnbound() {
        return Inherit.SubLoader::loadClass;
    }

    public BoundLoader loaderBound(Inherit.SubLoader loader) {
        return loader::loadClass;
    }

    public Object arrayClone(String[] values) {
        return values.clone();
    }

    public Object intClone(int[] values) {
        return values.clone();
    }

    public Object sysOut() {
        return System.out;
    }

    public Object fdIn() {
        return FileDescriptor.in;
    }

    public Object arrayNew(Class<?> type) {
        return Array.newInstance(type, 1);
    }

    public Class<?> nest(Class<?> type) {
        return type.getNestHost();
    }

    public ClassLoader context() {
        return Thread.currentThread().getContextClassLoader();
    }

    public Charset charset() {
        return Charset.forName("UTF-8");
    }

    public void property() {
        System.setProperty("jdbc.drivers", "rev.r5.Marker");
    }

    public Object tool() {
        return ToolProvider.findFirst("javac");
    }

    public Object filter() {
        return java.io.ObjectInputFilter.Config.createFilter("rev.r5.*;!*");
    }

    public Object drivers() {
        return DriverManager.getDrivers();
    }

    public MessageDigest digest() throws Exception {
        return MessageDigest.getInstance("SHA-256");
    }

    public KeyFactory keys() throws Exception {
        return KeyFactory.getInstance("RSA");
    }

    public Cipher cipher() throws Exception {
        return Cipher.getInstance("AES");
    }

    public DocumentBuilderFactory documents() {
        return DocumentBuilderFactory.newInstance();
    }

    @SuppressWarnings("deprecation")
    public URL url() throws Exception {
        return new URL("http://example.invalid/x");
    }

    public void handler() {
        URL.setURLStreamHandlerFactory(null);
    }

    public HttpServer http() throws Exception {
        return HttpServer.create(new InetSocketAddress(0), 0);
    }

    public boolean jfr() {
        return FlightRecorder.isInitialized();
    }

    public String nodeName(Node node) {
        return node.getNodeName();
    }

    @SuppressWarnings("deprecation")
    public XMLReader reader() throws SAXException {
        return XMLReaderFactory.createXMLReader();
    }

    @SuppressWarnings("deprecation")
    public XMLReader readerNamed(String name) throws SAXException {
        return XMLReaderFactory.createXMLReader(name);
    }

    public Object module(Class<?> type) {
        return type.getModule().isNamed();
    }
}
