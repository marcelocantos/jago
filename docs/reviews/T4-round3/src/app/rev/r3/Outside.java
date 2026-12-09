package rev.r3;

import java.io.ByteArrayInputStream;
import java.lang.foreign.Arena;
import java.lang.foreign.SymbolLookup;
import java.net.URL;
import java.net.URLStreamHandler;
import java.net.URLStreamHandlerFactory;
import java.nio.charset.Charset;
import java.security.KeyFactory;
import java.security.MessageDigest;
import java.sql.DriverManager;
import java.util.spi.ToolProvider;
import javax.crypto.Cipher;
import javax.management.MBeanServer;
import javax.management.MBeanServerFactory;
import javax.management.ObjectName;
import javax.xml.parsers.DocumentBuilderFactory;
import javax.xml.parsers.SAXParserFactory;
import javax.xml.stream.XMLInputFactory;
import javax.xml.transform.TransformerFactory;
import javax.xml.validation.SchemaFactory;
import javax.xml.XMLConstants;

/**
 * JDK entry points outside the denied types and packages.
 * One call per method so the sweep report names the case.
 */
public class Outside {
    public void contextLoader(ClassLoader loader) {
        Thread.currentThread().setContextClassLoader(loader);
        Thread.currentThread().getContextClassLoader();
    }

    public Charset charset() {
        return Charset.forName("UTF-8");
    }

    public void driver(String url) throws Exception {
        DriverManager.getConnection(url);
    }

    public void drivers() {
        DriverManager.getDrivers();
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

    public DocumentBuilderFactory documentsNamed(ClassLoader loader) throws Exception {
        return DocumentBuilderFactory.newInstance(
                "com.sun.org.apache.xerces.internal.jaxp.DocumentBuilderFactoryImpl", loader);
    }

    public SAXParserFactory saxNamed(ClassLoader loader) throws Exception {
        return SAXParserFactory.newInstance(
                "com.sun.org.apache.xerces.internal.jaxp.SAXParserFactoryImpl", loader);
    }

    public XMLInputFactory xmlInput() {
        return XMLInputFactory.newInstance();
    }

    public XMLInputFactory xmlInputId(ClassLoader loader) {
        return XMLInputFactory.newFactory(XMLInputFactory.class.getName(), loader);
    }

    public TransformerFactory transformers() {
        return TransformerFactory.newInstance();
    }

    public TransformerFactory transformersNamed(ClassLoader loader) throws Exception {
        return TransformerFactory.newInstance(
                "com.sun.org.apache.xalan.internal.xsltc.trax.TransformerFactoryImpl", loader);
    }

    public SchemaFactory schemaNamed(ClassLoader loader) throws Exception {
        return SchemaFactory.newInstance(
                XMLConstants.W3C_XML_SCHEMA_NS_URI,
                "com.sun.org.apache.xerces.internal.jaxp.validation.XMLSchemaFactory",
                loader);
    }

    public void properties() {
        System.setProperty("javax.xml.parsers.DocumentBuilderFactory",
                "com.sun.org.apache.xerces.internal.jaxp.DocumentBuilderFactoryImpl");
        System.setProperty("jdbc.drivers", "rev.r3.Marker");
    }

    public void exec() throws Exception {
        Runtime.getRuntime().exec("true");
    }

    public ProcessBuilder process() {
        return new ProcessBuilder("true");
    }

    public Object toolSpi() {
        return ToolProvider.findFirst("javac");
    }

    public Object toolJavac() {
        return javax.tools.ToolProvider.getSystemJavaCompiler();
    }

    public Object mbean(MBeanServer server) throws Exception {
        return server.createMBean("rev.r3.Marker", (ObjectName) null);
    }

    public Object mbeanNew() throws Exception {
        return MBeanServerFactory.newMBeanServer().instantiate("rev.r3.Marker");
    }

    public Object filter() {
        return java.io.ObjectInputFilter.Config.createFilter("rev.r3.*;!*");
    }

    public void filterSet() {
        java.io.ObjectInputFilter.Config.setSerialFilter(null);
    }

    public Object xmlDecoder() {
        return new java.beans.XMLDecoder(new ByteArrayInputStream(new byte[0]));
    }

    public SymbolLookup library() {
        return SymbolLookup.libraryLookup("c", Arena.global());
    }

    @SuppressWarnings("deprecation")
    public URL url() throws Exception {
        return new URL("http://example.invalid/x");
    }

    public void handlerFactory() {
        URL.setURLStreamHandlerFactory(new URLStreamHandlerFactory() {
            public URLStreamHandler createURLStreamHandler(String protocol) {
                return null;
            }
        });
    }
}
