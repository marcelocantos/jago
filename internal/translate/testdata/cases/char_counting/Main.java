package cases.char_counting;

import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.TreeMap;

public class Main {
    static boolean anagram(String a, String b) {
        int[] counts = new int[26];
        for (char c : a.toLowerCase().toCharArray()) {
            if (c >= 'a' && c <= 'z') {
                counts[c - 'a']++;
            }
        }
        for (char c : b.toLowerCase().toCharArray()) {
            if (c >= 'a' && c <= 'z') {
                counts[c - 'a']--;
            }
        }
        for (int n : counts) {
            if (n != 0) {
                return false;
            }
        }
        return true;
    }

    static String rle(String s) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < s.length();) {
            int j = i;
            while (j < s.length() && s.charAt(j) == s.charAt(i)) {
                j++;
            }
            sb.append(s.charAt(i));
            if (j - i > 1) {
                sb.append(j - i);
            }
            i = j;
        }
        return sb.toString();
    }

    static String unrle(String s) {
        StringBuilder sb = new StringBuilder();
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            int n = 0;
            while (i + 1 < s.length() && Character.isDigit(s.charAt(i + 1))) {
                n = n * 10 + (s.charAt(++i) - '0');
            }
            sb.append(String.valueOf(c).repeat(Math.max(n, 1)));
        }
        return sb.toString();
    }

    static String hex(byte[] bytes) {
        char[] digits = "0123456789abcdef".toCharArray();
        char[] out = new char[bytes.length * 2];
        for (int i = 0; i < bytes.length; i++) {
            out[2 * i] = digits[(bytes[i] >> 4) & 0xF];
            out[2 * i + 1] = digits[bytes[i] & 0xF];
        }
        return new String(out);
    }

    static int vowels(String s) {
        int n = 0;
        for (int i = 0; i < s.length(); i++) {
            switch (Character.toLowerCase(s.charAt(i))) {
                case 'a', 'e', 'i', 'o', 'u' -> n++;
                default -> {
                }
            }
        }
        return n;
    }

    public static void main(String[] args) {
        String text = "Hello, World! Hello, Java 21.";
        int[] ascii = new int[128];
        int letters = 0, digits = 0, spaces = 0, upper = 0, other = 0;
        for (char c : text.toCharArray()) {
            ascii[c]++;
            if (Character.isLetter(c)) {
                letters++;
                if (Character.isUpperCase(c)) {
                    upper++;
                }
            } else if (Character.isDigit(c)) {
                digits++;
            } else if (Character.isWhitespace(c)) {
                spaces++;
            } else {
                other++;
            }
        }
        Map<Character, Integer> freq = new TreeMap<>();
        Map<Character, Integer> firstSeen = new LinkedHashMap<>();
        for (int i = 0; i < text.length(); i++) {
            char c = Character.toLowerCase(text.charAt(i));
            if (Character.isLetter(c)) {
                freq.merge(c, 1, Integer::sum);
                firstSeen.putIfAbsent(c, i);
            }
        }
        char most = ' ';
        int best = 0;
        for (Map.Entry<Character, Integer> e : freq.entrySet()) {
            if (e.getValue() > best) {
                best = e.getValue();
                most = e.getKey();
            }
        }
        System.out.println(letters + " " + digits + " " + spaces + " " + upper + " " + other + " " + ascii['l'] + ascii['o'] + ascii[' '] + " " + freq + " " + firstSeen + " " + most + best + " " + vowels(text));
        System.out.println(anagram("Listen", "Silent") + " " + anagram("Dormitory", "dirty room") + " " + anagram("abc", "abd") + " " + rle("aaabccddddde") + " " + unrle(rle("aaabccddddde")) + " " + rle("") + rle("x") + " " + unrle("a12b") .length() + " " + hex(new byte[] {0, 15, 16, (byte) 255, (byte) 0x80, 127}) + " " + hex("Hi".getBytes(java.nio.charset.StandardCharsets.UTF_8)));
        char[] sortedChars = text.replaceAll("[^A-Za-z]", "").toCharArray();
        Arrays.sort(sortedChars);
        StringBuilder caesar = new StringBuilder();
        for (char c : "xyz ABC".toCharArray()) {
            if (Character.isLetter(c)) {
                char base = Character.isUpperCase(c) ? 'A' : 'a';
                c = (char) ((c - base + 3) % 26 + base);
            }
            caesar.append(c);
        }
        int checksum = 0;
        for (char c : text.toCharArray()) {
            checksum = (checksum * 31 + c) % 65521;
        }
        char maxChar = 0;
        for (char c : text.toCharArray()) {
            if (c > maxChar) {
                maxChar = c;
            }
        }
        System.out.println(new String(sortedChars) + " " + caesar + " " + checksum + " " + maxChar + (int) maxChar + " " + (char) (maxChar - 32) + " " + ('a' < 'b') + ('Z' < 'a') + ('9' < 'A') + " " + (int) Character.forDigit(7, 10) + Character.getNumericValue('z') + " " + "abc".chars().map(c -> c - 'a' + 1).sum());
    }
}
