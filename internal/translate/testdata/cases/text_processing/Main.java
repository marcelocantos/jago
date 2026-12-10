package cases.text_processing;

import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Collectors;

public class Main {
    static List<String> csv(String line) {
        List<String> out = new ArrayList<>();
        StringBuilder cur = new StringBuilder();
        boolean quoted = false;
        for (int i = 0; i < line.length(); i++) {
            char c = line.charAt(i);
            if (quoted) {
                if (c == '"') {
                    if (i + 1 < line.length() && line.charAt(i + 1) == '"') {
                        cur.append('"');
                        i++;
                    } else {
                        quoted = false;
                    }
                } else {
                    cur.append(c);
                }
            } else if (c == '"') {
                quoted = true;
            } else if (c == ',') {
                out.add(cur.toString());
                cur.setLength(0);
            } else {
                cur.append(c);
            }
        }
        out.add(cur.toString());
        return out;
    }

    static String camelToSnake(String s) {
        StringBuilder sb = new StringBuilder();
        for (char c : s.toCharArray()) {
            if (Character.isUpperCase(c)) {
                if (sb.length() > 0) {
                    sb.append('_');
                }
                sb.append(Character.toLowerCase(c));
            } else {
                sb.append(c);
            }
        }
        return sb.toString();
    }

    static String snakeToCamel(String s) {
        StringBuilder sb = new StringBuilder();
        boolean upper = false;
        for (char c : s.toCharArray()) {
            if (c == '_') {
                upper = true;
            } else {
                sb.append(upper ? Character.toUpperCase(c) : c);
                upper = false;
            }
        }
        return sb.toString();
    }

    static String wrap(String text, int width) {
        StringBuilder out = new StringBuilder();
        int col = 0;
        for (String word : text.split("\\s+")) {
            if (col > 0 && col + 1 + word.length() > width) {
                out.append('\n');
                col = 0;
            } else if (col > 0) {
                out.append(' ');
                col++;
            }
            out.append(word);
            col += word.length();
        }
        return out.toString();
    }

    static boolean palindrome(String s) {
        String t = s.toLowerCase().replaceAll("[^a-z0-9]", "");
        return new StringBuilder(t).reverse().toString().equals(t);
    }

    static Map<String, String> query(String q) {
        Map<String, String> out = new LinkedHashMap<>();
        for (String pair : q.split("&")) {
            if (pair.isEmpty()) {
                continue;
            }
            int eq = pair.indexOf('=');
            String k = eq < 0 ? pair : pair.substring(0, eq);
            String v = eq < 0 ? "" : pair.substring(eq + 1);
            out.merge(k, v.replace('+', ' '), (a, b) -> a + "," + b);
        }
        return out;
    }

    public static void main(String[] args) {
        String text = "It was the best of times, it was the worst of times; it was the age of wisdom.";
        Map<String, Integer> freq = new TreeMap<>();
        for (String w : text.toLowerCase().split("[^a-z]+")) {
            if (!w.isEmpty()) {
                freq.merge(w, 1, Integer::sum);
            }
        }
        String top = freq.entrySet().stream().sorted((a, b) -> b.getValue() != a.getValue() ? b.getValue() - a.getValue() : a.getKey().compareTo(b.getKey())).limit(4).map(e -> e.getKey() + "=" + e.getValue()).collect(Collectors.joining(", "));
        System.out.println(freq + " | " + top + " | " + text.chars().filter(Character::isLetter).count() + " " + text.split("\\s+").length + " " + text.split("[.;,]").length);
        System.out.println("" + csv("a,b,c") + csv("\"x,y\",z") + csv("he said \"\"hi\"\"") + csv("\"he said \"\"hi\"\"\",,") + csv("") + " " + csv(",").size() + " " + camelToSnake("camelCaseToSnakeCase") + " " + camelToSnake("HTTPServer") + " " + snakeToCamel("snake_case_to_camel") + " " + snakeToCamel("_leading__double_") + " " + palindrome("A man, a plan, a canal: Panama") + palindrome("not one") + " " + query("a=1&b=two+words&a=3&flag&&c="));
        System.out.println(wrap("The quick brown fox jumps over the lazy dog and keeps running far away", 16).replace("\n", "|"));
        Pattern kv = Pattern.compile("(\\w+)\\s*[:=]\\s*(\"[^\"]*\"|\\S+)");
        Matcher m = kv.matcher("name: \"Ann Lee\" age=31 city : Oslo  empty=\"\"");
        StringBuilder found = new StringBuilder();
        while (m.find()) {
            found.append(m.group(1)).append("->").append(m.group(2).replace("\"", "")).append('@').append(m.start()).append("; ");
        }
        Pattern date = Pattern.compile("(?<y>\\d{4})-(?<m>\\d{2})-(?<d>\\d{2})");
        Matcher dm = date.matcher("from 2024-01-31 to 2025-12-01");
        List<String> dates = new ArrayList<>();
        while (dm.find()) {
            dates.add(dm.group("d") + "/" + dm.group("m") + "/" + dm.group("y"));
        }
        System.out.println(found + " " + dates + " " + "2024-01-31".replaceAll("(\\d+)-(\\d+)-(\\d+)", "$3.$2.$1") + " " + "a1b22c333".replaceAll("\\d+", "#") + " " + "  trim   inner   spaces ".trim().replaceAll("\\s+", " ") + " " + "Hello World".replaceAll("(?i)[aeiou]", "") + " " + Pattern.matches("[a-z]+\\d?", "abc1") + " " + "x".matches("") + " " + String.join("|", "a, b;c  d".split("[,;\\s]+")) + " " + Pattern.compile("\\.").split("a.b.c").length + " " + Pattern.quote("a.b") + " " + "a.b".replaceAll(Pattern.quote("."), "-") + " " + Matcher.quoteReplacement("$1\\"));
    }
}
