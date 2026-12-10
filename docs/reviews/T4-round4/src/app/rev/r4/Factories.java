package rev.r4;

import javax.sql.rowset.RowSetProvider;
import javax.sql.rowset.spi.SyncFactory;
import javax.xml.XMLConstants;
import javax.xml.datatype.DatatypeFactory;
import javax.xml.parsers.DocumentBuilderFactory;
import javax.xml.parsers.SAXParserFactory;
import javax.xml.stream.XMLEventFactory;
import javax.xml.stream.XMLInputFactory;
import javax.xml.stream.XMLOutputFactory;
import javax.xml.transform.TransformerFactory;
import javax.xml.validation.SchemaFactory;
import javax.xml.xpath.XPathFactory;
import org.xml.sax.helpers.XMLReaderFactory;

/**
 * Factory overloads. A method whose parameter is an implementation
 * class name is a class load. A method whose parameter is a schema
 * language, an object-model URI, or a factory id is not.
 */
public class Factories {
    public void documentNoArg() {
        DocumentBuilderFactory.newInstance();
    }

    public void documentNamed(String name, ClassLoader loader) {
        DocumentBuilderFactory.newInstance(name, loader);
    }

    public void documentDefault() {
        DocumentBuilderFactory.newDefaultInstance();
    }

    public void documentNsNoArg() {
        DocumentBuilderFactory.newNSInstance();
    }

    public void documentNsNamed(String name, ClassLoader loader) {
        DocumentBuilderFactory.newNSInstance(name, loader);
    }

    public void saxNoArg() {
        SAXParserFactory.newInstance();
    }

    public void saxNamed(String name, ClassLoader loader) {
        SAXParserFactory.newInstance(name, loader);
    }

    public void saxNsNoArg() {
        SAXParserFactory.newNSInstance();
    }

    public void saxNsNamed(String name, ClassLoader loader) {
        SAXParserFactory.newNSInstance(name, loader);
    }

    public void transformerNoArg() {
        TransformerFactory.newInstance();
    }

    public void transformerNamed(String name, ClassLoader loader) {
        TransformerFactory.newInstance(name, loader);
    }

    public void schemaLang(String language) {
        SchemaFactory.newInstance(language);
    }

    public void schemaNamed(String language, String name, ClassLoader loader) {
        SchemaFactory.newInstance(language, name, loader);
    }

    public void schemaW3c(ClassLoader loader) {
        SchemaFactory.newInstance(XMLConstants.W3C_XML_SCHEMA_NS_URI,
                "com.sun.org.apache.xerces.internal.jaxp.validation.XMLSchemaFactory", loader);
    }

    public void xpathNoArg() throws Exception {
        XPathFactory.newInstance();
    }

    public void xpathUri(String uri) throws Exception {
        XPathFactory.newInstance(uri);
    }

    public void xpathNamed(String uri, String name, ClassLoader loader) throws Exception {
        XPathFactory.newInstance(uri, name, loader);
    }

    public void datatypeNoArg() throws Exception {
        DatatypeFactory.newInstance();
    }

    public void datatypeNamed(String name, ClassLoader loader) throws Exception {
        DatatypeFactory.newInstance(name, loader);
    }

    public void xmlInputNoArg() {
        XMLInputFactory.newInstance();
    }

    public void xmlInputFactoryId(String id, ClassLoader loader) {
        XMLInputFactory.newFactory(id, loader);
    }

    public void xmlInputInstanceId(String id, ClassLoader loader) {
        XMLInputFactory.newInstance(id, loader);
    }

    public void xmlOutputNoArg() {
        XMLOutputFactory.newInstance();
    }

    public void xmlOutputFactoryId(String id, ClassLoader loader) {
        XMLOutputFactory.newFactory(id, loader);
    }

    public void xmlEventNoArg() {
        XMLEventFactory.newInstance();
    }

    public void xmlEventFactoryId(String id, ClassLoader loader) {
        XMLEventFactory.newFactory(id, loader);
    }

    public void rowsetNoArg() throws Exception {
        RowSetProvider.newFactory();
    }

    public void rowsetNamed(String name, ClassLoader loader) throws Exception {
        RowSetProvider.newFactory(name, loader);
    }

    public void syncByName(String providerId) throws Exception {
        SyncFactory.getInstance(providerId);
    }

    @SuppressWarnings("deprecation")
    public void readerNoArg() throws Exception {
        XMLReaderFactory.createXMLReader();
    }

    @SuppressWarnings("deprecation")
    public void readerNamed(String name) throws Exception {
        XMLReaderFactory.createXMLReader(name);
    }
}
