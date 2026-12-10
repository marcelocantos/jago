package cases.regex_quantifiers_lookaround;

import java.util.regex.*;

public class Main {
    static void showAll(String pat, String input) {
        Matcher m = Pattern.compile(pat).matcher(input);
        StringBuilder sb = new StringBuilder();
        while (m.find()) {
            if (sb.length() > 0) sb.append(", ");
            sb.append("[").append(m.start()).append("..").append(m.end()).append(":").append(m.group()).append("]");
        }
        System.out.println(pat + " on " + input + " -> " + sb);
    }

    public static void main(String[] args) {
        // Greedy vs lazy vs possessive
        showAll("a.*b", "a1b2b3b");
        showAll("a.*?b", "a1b2b3b");
        showAll("a.*+b", "a1b2b3b");
        showAll("a++ab", "aaab");
        showAll("a+ab", "aaab");
        showAll("a{1,3}?b", "aaaab");
        showAll("a{1,3}+a", "aaa");

        // Atomic group
        showAll("(?>a+)ab", "aaab");
        showAll("(?>ab|a)b", "ab");

        // Positive & negative lookahead
        showAll("\\w+(?==)", "a=1 b=2 c");
        showAll("\\w+(?!=)", "a=1 b=2");

        // Positive & negative lookbehind (fixed and variable-length bounded!)
        showAll("(?<=\\$)\\d+", "$100 200 $300");
        showAll("(?<!\\$)\\b\\d+", "$100 200 $300");
        showAll("(?<=a{1,3})b", "b ab aab aaab aaaab");

        // Backreferences and named groups
        showAll("\\b(\\w+)\\s+\\1\\b", "the the cat sat sat on");
        Matcher nm = Pattern.compile("(?<tag>[a-z]+)=\\k<tag>").matcher("foo=foo bar=baz x=x");
        while (nm.find()) {
            System.out.println("named: tag=" + nm.group("tag") + " full=" + nm.group());
        }
    }
}
