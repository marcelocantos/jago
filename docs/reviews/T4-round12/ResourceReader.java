package recipe;

import java.io.*;
import java.nio.charset.StandardCharsets;
import java.util.*;
import java.util.zip.GZIPInputStream;
import javax.xml.parsers.DocumentBuilderFactory;
import org.springframework.context.support.GenericXmlApplicationContext;
import org.yaml.snakeyaml.Yaml;

public class ResourceReader {
    public static void main(String[] args) throws Exception {
        String mode = args[0];
        if (mode.equals("dependency-xml")) {
            try (var context = new GenericXmlApplicationContext("classpath:menu.xml")) {
                System.out.println("BEAN " + context.getBean("menu").getClass().getName());
            }
            return;
        }
        String type;
        try (var input = ResourceReader.class.getResourceAsStream("/selection")) {
            type = switch (mode) {
                case "split" -> String.join(".", "menu", args[1]);
                case "utf16" -> new String(input.readAllBytes(), StandardCharsets.UTF_16);
                case "gzip" -> new String(new GZIPInputStream(input).readAllBytes(), StandardCharsets.UTF_8);
                case "base64" -> new String(Base64.getDecoder().decode(input.readAllBytes()), StandardCharsets.UTF_8);
                case "serialized" -> {
                    try (var data = new ObjectInputStream(input)) {
                        data.setObjectInputFilter(ObjectInputFilter.Config.createFilter("java.lang.String;!*"));
                        yield (String) data.readObject();
                    }
                }
                case "yaml" -> new Yaml().<Map<String, String>>load(input).get("use");
                case "entity" -> {
                    var factory = DocumentBuilderFactory.newInstance();
                    factory.setAttribute("http://javax.xml.XMLConstants/property/accessExternalDTD", "");
                    yield factory.newDocumentBuilder().parse(input).getDocumentElement().getTextContent();
                }
                default -> {
                    var properties = new Properties();
                    properties.load(input);
                    yield properties.getProperty("choice");
                }
            };
        }
        try {
            System.out.println("TYPE " + Class.forName(type).getName());
        } catch (ClassNotFoundException e) {
            System.out.println("MISSING " + type);
        }
    }
}
