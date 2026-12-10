package labels;

import java.io.InputStreamReader;
import java.nio.charset.Charset;
import java.util.Properties;

public class LabelReader {
    public static void main(String[] args) throws Exception {
        var config = new Properties();
        try (var reader = new InputStreamReader(LabelReader.class.getResourceAsStream("/labels.properties"), Charset.forName(args[0]))) {
            config.load(reader);
        }
        var type = Class.forName(config.getProperty("formatter"));
        System.out.println("LABEL " + type.getDeclaredConstructor().newInstance());
    }
}
