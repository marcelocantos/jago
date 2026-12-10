// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

// HttpStatusTable prints the org.springframework.http.HttpStatus enum of
// the Spring on its class path as JSON: every constant (name, code,
// reason phrase, whether deprecated) and the constant HttpStatus.resolve
// answers for every code from 100 to 599. rt/web's reason phrases and
// status names are generated from it (internal/genstatus), so they are
// Spring's and not recalled. Run it through rt/web/testdata/httpstatus/record.sh.
import java.lang.reflect.Field;
import org.springframework.http.HttpStatus;
import org.springframework.core.SpringVersion;

public class HttpStatusTable {
    static String q(String s) {
        StringBuilder b = new StringBuilder("\"");
        for (char c : s.toCharArray()) {
            if (c == '"' || c == '\\') { b.append('\\'); }
            b.append(c);
        }
        return b.append('"').toString();
    }

    public static void main(String[] args) throws Exception {
        StringBuilder out = new StringBuilder();
        out.append("{\n  \"spring\": ").append(q(SpringVersion.getVersion())).append(",\n  \"constants\": [\n");
        boolean first = true;
        for (HttpStatus s : HttpStatus.values()) {
            Field f = HttpStatus.class.getField(s.name());
            if (!first) { out.append(",\n"); }
            first = false;
            out.append("    {\"name\": ").append(q(s.name())).append(", \"code\": ").append(s.value())
               .append(", \"reason\": ").append(q(s.getReasonPhrase()))
               .append(", \"deprecated\": ").append(f.isAnnotationPresent(Deprecated.class)).append("}");
        }
        out.append("\n  ],\n  \"resolve\": {");
        first = true;
        for (int code = 100; code < 600; code++) {
            HttpStatus s = HttpStatus.resolve(code);
            if (s == null) { continue; }
            if (!first) { out.append(", "); }
            first = false;
            out.append(q(Integer.toString(code))).append(": ").append(q(s.name()));
        }
        out.append("}\n}\n");
        System.out.print(out);
    }
}
