// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;
import java.util.TreeMap;
import java.util.LinkedHashSet;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/**
 * Lists the constants of every enum type a bindable property has, from the
 * jars of a recorder build, so that the harmless falsification can set a
 * property to each of them:
 *
 *   java -cp "<recorder lib>/*" EnumDump.java boot-3.5.json enums-3.5.json
 *
 * The input is the property list genconfig extracted (boot-<line>.json).
 */
public class EnumDump {
    public static void main(String[] args) throws Exception {
        // The property types, as the extractor wrote them ("type": "...").
        Set<String> types = new LinkedHashSet<>();
        Matcher found = Pattern.compile("\"type\":\\s*\"([^\"]+)\"").matcher(Files.readString(Path.of(args[0])));
        while (found.find()) {
            types.add(found.group(1));
        }
        Map<String, String[]> out = new TreeMap<>();
        for (String type : types) {
            if (type.contains("<")) {
                continue;
            }
            try {
                Class<?> c = Class.forName(type, false, EnumDump.class.getClassLoader());
                if (c.isEnum()) {
                    Object[] constants = c.getEnumConstants();
                    String[] names = new String[constants.length];
                    for (int i = 0; i < constants.length; i++) {
                        names[i] = ((Enum<?>) constants[i]).name();
                    }
                    out.put(type, names);
                }
            } catch (Throwable ignored) {
                // Not loadable here: the property has no enum values to try.
            }
        }
        StringBuilder json = new StringBuilder("{\n  \"enums\": {");
        String sep = "\n";
        for (Map.Entry<String, String[]> e : out.entrySet()) {
            json.append(sep).append("    \"").append(e.getKey()).append("\": [");
            for (int i = 0; i < e.getValue().length; i++) {
                json.append(i == 0 ? "" : ", ").append('"').append(e.getValue()[i]).append('"');
            }
            json.append("]");
            sep = ",\n";
        }
        json.append("\n  }\n}\n");
        Files.writeString(Path.of(args[1]), json.toString());
    }
}
