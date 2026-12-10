package cases.r2_case_special;

/** Ligatures, final sigma, supplementary characters, and ignore-case compares. */
public class Main {
    static String cps(String s) {
        StringBuilder sb = new StringBuilder();
        s.codePoints().forEach(cp -> sb.append(Integer.toHexString(cp)).append(' '));
        return sb.toString();
    }
    static void map(String s) {
        String lo = s.toLowerCase();
        String up = s.toUpperCase();
        System.out.println("in " + cps(s) + " lo " + cps(lo) + " up " + cps(up));
    }

    public static void main(String[] args) {
        map("ΟΣ-ΟΣ");
        map("ﬁle");
        map("ﬂag");
        map("ﬀ");
        map("ﬃ");
        map("ﬄ");
        map("ß");
        map("Σ");
        map("σ");
        map("ς");
        map("AΣ");
        map("Σ ");
        map("a\uD83D\uDE00b");
        System.out.println("eq " + "İ".equalsIgnoreCase("i") + " " + "ß".equalsIgnoreCase("SS") + " " + "ﬁ".equalsIgnoreCase("FI"));
        System.out.println("cmp " + "ﬁle".compareToIgnoreCase("FILE") + " " + "Σ".compareToIgnoreCase("σ"));
        System.out.println("reg " + "ﬁle".regionMatches(true, 0, "FILE", 0, 4) + " " + "abc".regionMatches(true, 1, "BC", 0, 2));
    }
}
