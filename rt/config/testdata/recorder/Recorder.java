// Copyright 2026 Marcelo Cantos
// SPDX-License-Identifier: Apache-2.0

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

import org.springframework.boot.WebApplicationType;
import org.springframework.boot.SpringApplication;
import org.springframework.boot.context.properties.bind.Bindable;
import org.springframework.boot.context.properties.bind.Binder;
import org.springframework.context.ConfigurableApplicationContext;
import org.springframework.context.annotation.Configuration;
import org.springframework.core.env.ConfigurableEnvironment;
import org.springframework.core.env.EnumerablePropertySource;
import org.springframework.core.env.Profiles;
import org.springframework.core.env.PropertySource;

/**
 * Recorder boots a real Spring Boot application with no beans of its own
 * and reports what the Environment resolved. It is the Java half of the
 * rt/config fixture recorder (see ../../README.md, "Re-recording").
 *
 * Run as: java -cp "<classpath dir>:<boot libs>/*" Recorder.java INPUT OUTPUT
 *
 * INPUT is a line-based file written by the Go recorder, one directive
 * per line: "arg\tVALUE" (an application argument), "default\tKEY\tVALUE"
 * (a SpringApplication default property), "query\tKEY" (a getProperty
 * call), "sub\tPREFIX" (a Binder map bind), "profile\tEXPR"
 * (acceptsProfiles). The working directory and the process environment
 * are the case's, set by the caller. OUTPUT receives JSON.
 */
public final class Recorder {
    @Configuration(proxyBeanMethods = false)
    static class Empty {
    }

    public static void main(String[] argv) throws IOException {
        List<String> args = new ArrayList<>();
        Map<String, Object> defaults = new LinkedHashMap<>();
        List<String> queries = new ArrayList<>();
        List<String> subs = new ArrayList<>();
        List<String> exprs = new ArrayList<>();
        for (String line : Files.readAllLines(Path.of(argv[0]), StandardCharsets.UTF_8)) {
            String[] f = line.split("\t", -1);
            switch (f[0]) {
                case "arg" -> args.add(f[1]);
                case "default" -> defaults.put(f[1], f[2]);
                case "query" -> queries.add(f[1]);
                case "sub" -> subs.add(f[1]);
                case "profile" -> exprs.add(f[1]);
                default -> throw new IllegalArgumentException("bad directive: " + line);
            }
        }
        StringBuilder sb = new StringBuilder();
        sb.append("{\n");
        SpringApplication app = new SpringApplication(Empty.class);
        app.setWebApplicationType(WebApplicationType.NONE);
        app.setLogStartupInfo(false);
        app.setRegisterShutdownHook(false);
        if (!defaults.isEmpty()) {
            app.setDefaultProperties(defaults);
        }
        ConfigurableApplicationContext ctx;
        try {
            ctx = app.run(args.toArray(new String[0]));
        } catch (Throwable t) {
            Throwable root = t;
            while (root.getCause() != null && root.getCause() != root) {
                root = root.getCause();
            }
            sb.append("\"error\":").append(quoted(t.getClass().getName() + ": " + first(t.getMessage())));
            sb.append(",\n\"root_error\":").append(quoted(root.getClass().getName() + ": " + first(root.getMessage())));
            sb.append("\n}\n");
            Files.writeString(Path.of(argv[1]), sb.toString(), StandardCharsets.UTF_8);
            System.exit(0);
            return;
        }
        ConfigurableEnvironment env = ctx.getEnvironment();
        sb.append("\"active_profiles\":").append(list(List.of(env.getActiveProfiles())));
        sb.append(",\n\"default_profiles\":").append(list(List.of(env.getDefaultProfiles())));
        List<String> sources = new ArrayList<>();
        Map<String, String> props = new TreeMap<>();
        Map<String, String> perSource = new TreeMap<>();
        for (PropertySource<?> ps : env.getPropertySources()) {
            sources.add(ps.getName());
            if (ps instanceof EnumerablePropertySource<?> eps && !ps.getName().equals("systemProperties") && !ps.getName().equals("systemEnvironment")) {
                List<String> names = new ArrayList<>(List.of(eps.getPropertyNames()));
                java.util.Collections.sort(names);
                perSource.put(ps.getName(), list(names));
                for (String name : names) {
                    props.putIfAbsent(name, answer(env, name));
                }
            }
        }
        sb.append(",\n\"property_sources\":").append(list(sources));
        sb.append(",\n\"properties\":").append(object(props));
        sb.append(",\n\"source_keys\":").append(object(perSource));
        Map<String, String> q = new TreeMap<>();
        for (String k : queries) {
            q.put(k, answer(env, k));
        }
        sb.append(",\n\"queries\":").append(object(q));
        Map<String, String> s = new TreeMap<>();
        for (String p : subs) {
            s.put(p, sub(env, p));
        }
        sb.append(",\n\"subs\":").append(object(s));
        Map<String, String> pr = new TreeMap<>();
        for (String e : exprs) {
            try {
                pr.put(e, "{\"result\":" + env.acceptsProfiles(Profiles.of(e)) + "}");
            } catch (RuntimeException ex) {
                pr.put(e, "{\"error\":" + quoted(ex.getClass().getName() + ": " + first(ex.getMessage())) + "}");
            }
        }
        sb.append(",\n\"profile_exprs\":").append(object(pr));
        sb.append("\n}\n");
        Files.writeString(Path.of(argv[1]), sb.toString(), StandardCharsets.UTF_8);
        ctx.close();
        System.exit(0);
    }

    private static String answer(ConfigurableEnvironment env, String key) {
        if (key.equals("spring.application.pid")) {
            // The process id differs on every run; the recording keeps a marker.
            return "{\"found\":true,\"value\":\"<pid>\"}";
        }
        try {
            String v = env.getProperty(key);
            if (v == null) {
                return "{\"found\":false}";
            }
            return "{\"found\":true,\"value\":" + quoted(v) + "}";
        } catch (RuntimeException e) {
            return "{\"error\":" + quoted(e.getClass().getName() + ": " + first(e.getMessage())) + "}";
        }
    }

    private static String sub(ConfigurableEnvironment env, String prefix) {
        try {
            Map<String, String> m = Binder.get(env).bind(prefix, Bindable.mapOf(String.class, String.class)).orElse(null);
            if (m == null) {
                return "{\"bound\":false}";
            }
            Map<String, String> sorted = new TreeMap<>();
            for (Map.Entry<String, String> e : m.entrySet()) {
                sorted.put(e.getKey(), quoted(e.getValue()));
            }
            return "{\"bound\":true,\"map\":" + object(sorted) + "}";
        } catch (RuntimeException e) {
            return "{\"error\":" + quoted(e.getClass().getName() + ": " + first(e.getMessage())) + "}";
        }
    }

    private static String first(String s) {
        if (s == null) {
            return "";
        }
        int i = s.indexOf('\n');
        return i < 0 ? s : s.substring(0, i);
    }

    private static String list(List<String> items) {
        StringBuilder sb = new StringBuilder("[");
        for (int i = 0; i < items.size(); i++) {
            if (i > 0) {
                sb.append(',');
            }
            sb.append(quoted(items.get(i)));
        }
        return sb.append(']').toString();
    }

    // object renders a map whose values are already JSON.
    private static String object(Map<String, String> rows) {
        StringBuilder sb = new StringBuilder("{");
        boolean first = true;
        for (Map.Entry<String, String> e : rows.entrySet()) {
            sb.append(first ? "\n" : ",\n");
            first = false;
            sb.append(quoted(e.getKey())).append(':').append(e.getValue());
        }
        return sb.append(first ? "}" : "\n}").toString();
    }

    private static String quoted(String s) {
        StringBuilder sb = new StringBuilder(s.length() + 2).append('"');
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            switch (c) {
                case '"' -> sb.append("\\\"");
                case '\\' -> sb.append("\\\\");
                case '\n' -> sb.append("\\n");
                case '\r' -> sb.append("\\r");
                case '\t' -> sb.append("\\t");
                default -> {
                    boolean lone = Character.isHighSurrogate(c) ? !(i + 1 < s.length() && Character.isLowSurrogate(s.charAt(i + 1)))
                            : Character.isLowSurrogate(c) && !(i > 0 && Character.isHighSurrogate(s.charAt(i - 1)));
                    if (c < 0x20 || lone) {
                        // A lone surrogate has no UTF-8 form: escape it.
                        sb.append(String.format("\\u%04x", (int) c));
                    } else {
                        sb.append(c);
                    }
                }
            }
        }
        return sb.append('"').toString();
    }
}
