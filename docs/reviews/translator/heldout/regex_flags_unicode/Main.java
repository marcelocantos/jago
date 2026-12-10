package cases.regex_flags_unicode;

import java.util.regex.*;

public class Main {
    public static void main(String[] args) {
        // Flags: CASE_INSENSITIVE, MULTILINE, DOTALL, UNICODE_CASE, COMMENTS, LITERAL
        System.out.println("ci=" + Pattern.compile("abc", Pattern.CASE_INSENSITIVE).matcher("AbC").matches());
        System.out.println("ml=" + Pattern.compile("^b$", Pattern.MULTILINE).matcher("a\nb\nc").find());
        System.out.println("dotall=" + Pattern.compile("a.b", Pattern.DOTALL).matcher("a\nb").matches()
            + " no=" + Pattern.compile("a.b").matcher("a\nb").matches());
        System.out.println("uc=" + Pattern.compile("é", Pattern.CASE_INSENSITIVE | Pattern.UNICODE_CASE).matcher("É").matches());
        System.out.println("comments=" + Pattern.compile("a # first\n b # second", Pattern.COMMENTS).matcher("ab").matches());
        System.out.println("literal=" + Pattern.compile("a.b*", Pattern.LITERAL).matcher("a.b*").matches()
            + " no=" + Pattern.compile("a.b*", Pattern.LITERAL).matcher("axbb").matches());

        // Inline flags
        System.out.println("inline=" + Pattern.compile("(?i)abc(?-i)def").matcher("ABCdef").matches()
            + " no=" + Pattern.compile("(?i)abc(?-i)def").matcher("ABCDEF").matches());

        // Unicode classes & class intersection & nested union
        System.out.println("pL=" + Pattern.compile("\\p{L}+").matcher("αβγ123").find());
        Matcher mL = Pattern.compile("\\p{L}+").matcher("123αβγ456");
        mL.find();
        System.out.println("pL grp=" + mL.group());

        Matcher mLu = Pattern.compile("\\p{Lu}+").matcher("aBCdÉFg");
        StringBuilder lus = new StringBuilder();
        while (mLu.find()) lus.append(mLu.group()).append(',');
        System.out.println("pLu=" + lus);

        System.out.println("pNd=" + Pattern.compile("\\p{Nd}+").matcher("987").matches());
        System.out.println("P_ASCII=" + Pattern.compile("\\P{ASCII}+").matcher("aéü1").find());

        // Class intersection [a-z&&[^bc]] and nested union [a-c[m-p]]
        System.out.println("inter: a=" + "a".matches("[a-z&&[^bc]]")
            + " b=" + "b".matches("[a-z&&[^bc]]")
            + " c=" + "c".matches("[a-z&&[^bc]]")
            + " d=" + "d".matches("[a-z&&[^bc]]"));
        System.out.println("union: b=" + "b".matches("[a-c[m-p]]")
            + " g=" + "g".matches("[a-c[m-p]]")
            + " n=" + "n".matches("[a-c[m-p]]"));

        // PatternSyntaxException
        try {
            Pattern.compile("(unclosed");
        } catch (PatternSyntaxException e) {
            System.out.println("pse: desc=" + e.getDescription() + " idx=" + e.getIndex() + " pat=" + e.getPattern());
        }
    }
}
