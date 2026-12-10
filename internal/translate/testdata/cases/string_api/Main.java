package cases.string_api;

import java.util.Arrays;
import java.util.List;
import java.util.stream.Collectors;

public class Main {
    static void split(String s, String re, int limit) {
        System.out.print(Arrays.toString(s.split(re, limit)) + s.split(re, limit).length + " ");
    }

    public static void main(String[] args) {
        String s = "  Hello, Wörld! \t";
        System.out.println("[" + s.trim() + "][" + s.strip() + "][" + s.stripLeading() + "][" + s.stripTrailing() + "] " + s.isBlank() + " " + "   ".isBlank() + " [" + "  x  ".trim() + "][" + "  x  ".strip() + "] " + s.length() + " " + s.trim().length());
        String t = "The quick brown fox";
        System.out.println(t.indexOf('q') + " " + t.indexOf("quick") + " " + t.indexOf('o', 13) + " " + t.lastIndexOf('o') + " " + t.lastIndexOf("o", 16) + " " + t.indexOf("") + " " + t.indexOf("zzz") + " " + t.lastIndexOf("") + " " + t.indexOf('x', 100) + " " + t.indexOf('T', -5) + " " + t.contains("brown") + " " + t.startsWith("quick", 4) + " " + t.endsWith("") + " " + t.charAt(4) + " " + t.codePointAt(4) + " " + t.substring(4, 9) + " " + t.subSequence(10, 15) + " " + t.substring(19).isEmpty());
        System.out.println(t.toUpperCase() + " " + t.toLowerCase() + " " + t.replace('o', '0') + " " + t.replace("quick", "slow") + " " + t.replaceAll("[aeiou]", "*") + " " + t.replaceFirst("\\s+", "_") + " " + t.replaceAll("(\\w+) (\\w+)", "$2 $1") + " " + t.concat("!") + " " + t.matches(".*fox") + " " + t.matches("fox") + " " + "a.b.c".replace(".", "\\") + " " + "aaa".replace("aa", "b") + " " + "x".repeat(3) + "|" + "x".repeat(0) + "|");
        System.out.println(t.compareTo("The quick") + " " + t.compareTo("Tha") + " " + "a".compareTo("b") + " " + "apple".compareToIgnoreCase("APPLE") + " " + "B".compareToIgnoreCase("a") + " " + t.equalsIgnoreCase("THE QUICK BROWN FOX") + " " + t.regionMatches(4, "quickly", 0, 5) + " " + t.regionMatches(true, 4, "QUICK", 0, 5) + " " + t.hashCode() + " " + "".hashCode() + " " + "Aa".hashCode() + " " + "BB".hashCode() + " " + t.equals(null) + " " + t.contentEquals(new StringBuilder(t)));
        split("a,b,,c,,", ",", 0);
        split("a,b,,c,,", ",", -1);
        split("a,b,,c,,", ",", 2);
        split("a,b,,c,,", ",", 10);
        split("", ",", 0);
        split(",", ",", 0);
        split(" a  b ", " ", 0);
        split("a1b22c333", "\\d+", 0);
        split("boo:and:foo", "o", 0);
        split("boo:and:foo", "o", -1);
        split("abc", "", 0);
        split("a|b", "|", 0);
        split("a|b", "\\|", 0);
        split("2024-01-02T03:04", "[-T:]", 0);
        System.out.println();
        System.out.println(String.join("-", "a", "b", "c") + " " + String.join(", ", List.of("x", "y")) + " " + String.join("", new String[0]) + "|" + String.valueOf(3.0) + String.valueOf(true) + String.valueOf('c') + String.valueOf(7L) + String.valueOf(new char[] {'h', 'i'}) + String.valueOf((Object) null) + " " + String.copyValueOf(new char[] {'a', 'b', 'c'}, 1, 2) + " " + new String(new char[] {'o', 'k'}) + " " + new String("copy") + " " + new String() + "|" + "%d%%".formatted(50) + " " + String.format("%5s|%-5s|%05d|%x|%.2f|%,d|%b|%c|%10.3e|%s", "ab", "cd", 42, 255, 3.14159, 1234567, true, 'z', 12345.678, null));
        char[] chars = "hello".toCharArray();
        Arrays.sort(chars);
        System.out.println(new String(chars) + " " + "hello".chars().sum() + " " + "héllo".chars().filter(c -> c > 127).count() + " " + "a😀b".length() + " " + "a😀b".codePointCount(0, 4) + " " + "a😀b".codePoints().count() + " " + "a😀b".codePointAt(1) + " " + (int) "a😀b".charAt(1) + " " + "a😀b".offsetByCodePoints(0, 2) + " " + new StringBuilder("a😀b").reverse() + " " + "a😀b".substring(1, 3) + " " + "a😀b".indexOf("b") + " " + "abc".chars().mapToObj(c -> String.valueOf((char) (c + 1))).collect(Collectors.joining()) + " " + "Straße".toUpperCase() + " " + "İ".toLowerCase().length() + " " + "ǅ".toLowerCase() + "ǅ".toUpperCase() + " " + "ΌΣΟΣ".toLowerCase());
        StringBuilder sb = new StringBuilder("0123456789");
        sb.insert(5, "-").replace(0, 2, "AB").deleteCharAt(sb.length() - 1).delete(3, 5).append(1.5f).append('c').append(true).append((Object) null).append(new char[] {'x'}).setCharAt(0, 'Z');
        sb.setLength(sb.length() - 2);
        System.out.println(sb + " " + sb.length() + " " + sb.indexOf("5") + " " + sb.lastIndexOf("l") + " " + sb.charAt(2) + " " + sb.substring(3) + " " + sb.substring(1, 3) + " " + sb.isEmpty() + " " + new StringBuilder().append(1).append(2L).append(3.0).toString() + " " + sb.compareTo(new StringBuilder("Z")) + " " + new StringBuilder("ab").equals(new StringBuilder("ab")));
        for (String op : new String[] {"charAt", "substring", "sub2", "repeat", "sbInsert", "sbDelete", "codePointAt"}) {
            try {
                switch (op) {
                    case "charAt" -> System.out.print("abc".charAt(3));
                    case "substring" -> System.out.print("abc".substring(4));
                    case "sub2" -> System.out.print("abc".substring(2, 1));
                    case "repeat" -> System.out.print("abc".repeat(-1));
                    case "sbInsert" -> System.out.print(new StringBuilder("abc").insert(9, "x"));
                    case "sbDelete" -> System.out.print(new StringBuilder("abc").delete(2, 1));
                    default -> System.out.print("abc".codePointAt(-1));
                }
            } catch (RuntimeException e) {
                System.out.println(op + ": " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
        }
        String a = "interned";
        String b = "inter" + "ned";
        System.out.println(a.equals(b) + " " + a.intern().equals(b.intern()) + " " + "".isEmpty() + " " + "x".isEmpty() + " " + "a\nb\r\nc".lines().collect(Collectors.toList()) + " " + "  indent".indent(2).replace("\n", "$") + " " + "Title".transform(x -> x + "!") + " " + "tEST".substring(0, 1).toUpperCase() + "tEST".substring(1).toLowerCase() + " " + "a-b_c".replaceAll("[-_]", "").chars().allMatch(Character::isLetter));
    }
}
