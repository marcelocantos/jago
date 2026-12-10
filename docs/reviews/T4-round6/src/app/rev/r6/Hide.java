package rev.r6;

import com.sun.net.httpserver.HttpServer;
import java.io.IOException;
import javax.crypto.Cipher;
import javax.naming.InitialContext;
import javax.naming.NamingException;
import javax.xml.parsers.DocumentBuilderFactory;
import jdk.jfr.FlightRecorder;
import org.w3c.dom.bootstrap.DOMImplementationRegistry;
import org.xml.sax.SAXException;
import org.xml.sax.helpers.XMLReaderFactory;

/**
 * Calls whose owner is a JDK type. A dependency jar can ship a class
 * of the same name. java.* is pinned to the JDK; the other prefixes
 * are the question.
 */
public class Hide {
    public Object charset() throws Exception {
        return java.nio.charset.Charset.forName("UTF-8");
    }

    public Object cipher() throws Exception {
        return Cipher.getInstance("AES");
    }

    public Object factoryNoArg() {
        return DocumentBuilderFactory.newInstance();
    }

    public Object factoryNamed() {
        return DocumentBuilderFactory.newInstance("x", null);
    }

    public Object dom() throws ClassNotFoundException, InstantiationException, IllegalAccessException, ClassCastException {
        return DOMImplementationRegistry.newInstance();
    }

    public Object readerNoArg() throws SAXException {
        return XMLReaderFactory.createXMLReader();
    }

    public Object readerNamed() throws SAXException {
        return XMLReaderFactory.createXMLReader("org.xml.sax.helpers.DefaultHandler");
    }

    public boolean flight() {
        return FlightRecorder.isInitialized();
    }

    public Object http() throws IOException {
        return HttpServer.create();
    }

    public Object naming() throws NamingException {
        return new InitialContext();
    }

    public Object forName() throws ClassNotFoundException {
        return Class.forName("java.lang.String");
    }
}
