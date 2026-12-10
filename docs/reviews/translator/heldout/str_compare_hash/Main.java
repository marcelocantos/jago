package cases.str_compare_hash;

public class Main {
    public static void main(String[] args) {
        String[] ss = {"", "a", "A", "abc", "abd", "ab", "café", "日本語", "\uD83D\uDE00", "\uE000", "\uFFFF", "a\u0000b"};
        for (String s : ss) {
            System.out.println("hash(" + s + ")=" + s.hashCode());
        }

        // Critical UTF-16 vs UTF-8/code-point ordering test!
        // U+1F600 is UTF-16 [0xD83D, 0xDE00]; U+E000 is UTF-16 [0xE000].
        // In UTF-16 code units: 0xD83D < 0xE000, so compareTo MUST be negative!
        String emoji = "\uD83D\uDE00";
        String pua = "\uE000";
        System.out.println("emoji.compareTo(pua): " + Integer.signum(emoji.compareTo(pua)) + " raw=" + emoji.compareTo(pua));
        System.out.println("pua.compareTo(emoji): " + Integer.signum(pua.compareTo(emoji)) + " raw=" + pua.compareTo(emoji));

        System.out.println("cmp: " + "abc".compareTo("abd") + " " + "abc".compareTo("ab") + " " + "a".compareTo("A"));
        System.out.println("cmpIC: " + "abc".compareToIgnoreCase("ABC") + " " + "abc".compareToIgnoreCase("ABD") + " " + "ß".compareToIgnoreCase("ss"));

        // String.intern
        String s1 = new StringBuilder("hel").append("lo").toString();
        String s2 = s1.intern();
        System.out.println("intern eq: " + s2.equals("hello"));
    }
}
