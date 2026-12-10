import java.io.BufferedReader;
import java.nio.file.Files;
import java.nio.file.Path;
import java.text.Normalizer;

class ReplayNFC {
    static String fromUnits(String hex) {
        var text = new StringBuilder();
        if (!hex.isEmpty()) {
            for (String unit : hex.split(" ")) text.append((char) Integer.parseInt(unit, 16));
        }
        return text.toString();
    }

    public static void main(String[] args) throws Exception {
        int seen = 0, different = 0;
        try (BufferedReader reader = Files.newBufferedReader(Path.of(args[0]))) {
            String line;
            while ((line = reader.readLine()) != null) {
                if (line.startsWith("#")) continue;
                String[] fields = line.split("\\t", -1);
                String actual = Normalizer.normalize(fromUnits(fields[0]), Normalizer.Form.NFC);
                if (!actual.equals(fromUnits(fields[1]))) {
                    if (different < 4) System.out.println("changed input " + fields[0]);
                    different++;
                }
                seen++;
            }
        }
        System.out.println("JDK " + Runtime.version() + ": " + different + " of " + seen + " recorded strings differ");
    }
}
