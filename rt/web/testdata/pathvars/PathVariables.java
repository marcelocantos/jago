// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// PathVariables parses each pattern of a file with the PathPatternParser of
// the Spring on its class path, and matches it against the path beside it.
// rt/web's pattern parser is held to the output (record.sh). Input lines are
// "pattern<TAB>path"; the output is one JSON object per line.
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;
import java.util.TreeMap;
import org.springframework.http.server.PathContainer;
import org.springframework.web.util.pattern.PathPattern;
import org.springframework.web.util.pattern.PathPatternParser;

public class PathVariables {
    static String q(String s) {
        StringBuilder b = new StringBuilder("\"");
        for (char c : s.toCharArray()) {
            if (c == '"' || c == '\\') { b.append('\\').append(c); }
            else if (c < 0x20 || c > 0x7e) { b.append(String.format("\\u%04x", (int) c)); }
            else { b.append(c); }
        }
        return b.append('"').toString();
    }

    public static void main(String[] args) throws Exception {
        for (String line : Files.readAllLines(Path.of(args[0]))) {
            if (line.isBlank() || line.startsWith("#")) { continue; }
            String[] parts = line.split("\t", -1);
            String pattern = parts[0];
            String path = parts[1];
            StringBuilder out = new StringBuilder("{\"pattern\":" + q(pattern) + ",\"path\":" + q(path));
            try {
                PathPattern pp = PathPatternParser.defaultInstance.parse(pattern);
                PathPattern.PathMatchInfo info = pp.matchAndExtract(PathContainer.parsePath(path));
                out.append(",\"ok\":true,\"matches\":").append(info != null);
                if (info != null) {
                    Map<String, String> vars = new TreeMap<>(info.getUriVariables());
                    out.append(",\"vars\":{");
                    boolean first = true;
                    for (Map.Entry<String, String> e : vars.entrySet()) {
                        if (!first) { out.append(','); }
                        first = false;
                        out.append(q(e.getKey())).append(':').append(q(e.getValue()));
                    }
                    out.append('}');
                }
            } catch (Exception e) {
                out.append(",\"ok\":false,\"error\":").append(q(String.valueOf(e.getMessage())));
            }
            System.out.println(out.append('}'));
        }
    }
}
