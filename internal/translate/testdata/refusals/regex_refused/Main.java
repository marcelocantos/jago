package cases.regex_refused;

import java.util.regex.Pattern;

// D80: what the runtime's java.util.regex does not reproduce is refused
// where a constant pattern is written; a pattern built at run time throws
// UnsupportedOperationException when it is compiled.
public class Main {
    static boolean named(String s) {
        return Pattern.compile("\\N{LATIN SMALL LETTER A}").matcher(s).matches();
    }

    static boolean grapheme(String s) {
        return s.matches("\\X+");
    }

    static String[] boundary(String s) {
        return s.split("\\b{g}");
    }

    static Pattern canon() {
        return Pattern.compile("å", Pattern.CANON_EQ);
    }

    static Pattern inlineCanon() {
        return Pattern.compile("(?c)a");
    }

    static boolean fine(String s) {
        return Pattern.compile("[a-z]+\\p{IsLatin}(?<n>x)\\k<n>").matcher(s).find() && s.matches("\\Q\\N\\E");
    }

    static Pattern dynamic(String re) {
        return Pattern.compile(re);
    }

    public static void main(String[] args) {
        System.out.println(named("a") + " " + grapheme("a") + " " + boundary("ab").length + " " + canon() + inlineCanon() + fine("aax") + dynamic("\\X"));
    }
}
