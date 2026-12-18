package gen.regexb;

import gen.common.Out;
import gen.common.Rng;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.regex.PatternSyntaxException;

/**
 * java.util.regex, the corners the first generator (gen/regex) draws too
 * rarely to pin down (the clean-room engine of 🎯T36 was written against
 * this and that one, with the JVM as the only authority):
 *
 * look-behind: bodies drawn from a grammar of every quantifier shape
 * (unbounded, counted, lazy, possessive) over characters, groups,
 * alternations, atomic groups and look-around, which the JVM accepts or
 * refuses as "does not have an obvious maximum length" by a rule of its
 * own (a 32-bit sum that may wrap), and which then match, or fail to, by
 * how far back it looks;
 *
 * group loops: counted loops over capture groups (frozen by the JVM once
 * past their minimum), zero-length bodies, outer loops of every kind, and
 * look-behind before and after supplementary characters;
 *
 * properties: for a name and a flag set, how many code points of the
 * basic and the first supplementary planes (and the tag block) the
 * property admits and a hash of which, so that every property table, its
 * POSIX, Java and script and block forms and what case-insensitivity
 * does to the cased ones are compared whole;
 *
 * the Matcher surface the first generator leaves alone: requireEnd,
 * toString, regions that move, and
 * what a null argument throws.
 *
 * Arguments: seed, number of cases.
 */
public class Main {
    static Rng rng;

    static String pick(String[] a) {
        return a[rng.nextInt(a.length)];
    }

    static final String[] LB_ATOMS = {"a", "b", "x", "[ab]", ".", "\\d", "\\b", "^", "$", "\\R", "(?:)", "(?=a)", "\\1", "\\h", "\\w", "\\x41"};

    static final String[] LB_QUANTS = {"?", "*", "+", "{0}", "{1}", "{2}", "{0,1}", "{0,2}", "{1,}", "{2,3}", "{0,}", "{3,5}"};

    static String lbQuant() {
        if (rng.chance(45)) {
            return "";
        }
        String q = pick(LB_QUANTS);
        int m = rng.nextInt(4);
        return q + (m == 1 ? "?" : m == 2 ? "+" : "");
    }

    static String lbAtom(int d) {
        int c = rng.nextInt(100);
        if (d > 3 || c < 35) {
            return pick(LB_ATOMS);
        }
        if (c < 50) {
            return "(" + lbAlt(d + 1) + ")";
        }
        if (c < 60) {
            return "(?:" + lbAlt(d + 1) + ")";
        }
        if (c < 64) {
            return "(?>" + lbAlt(d + 1) + ")";
        }
        if (c < 68) {
            return "(?=" + lbAlt(d + 1) + ")";
        }
        if (c < 71) {
            return "(?<!" + lbAlt(d + 1) + ")";
        }
        if (c < 74) {
            return "(?<n" + rng.nextInt(10) + ">" + lbAlt(d + 1) + ")";
        }
        return pick(new String[]{"a", "b", "[ab]", "."});
    }

    static String lbSeq(int d) {
        StringBuilder b = new StringBuilder();
        for (int i = 1 + rng.nextInt(3); i > 0; i--) {
            b.append(lbAtom(d)).append(lbQuant());
        }
        return b.toString();
    }

    static String lbAlt(int d) {
        StringBuilder b = new StringBuilder(lbSeq(d));
        for (int i = rng.nextInt(10) < 3 ? 1 + rng.nextInt(2) : 0; i > 0; i--) {
            b.append('|').append(lbSeq(d));
        }
        return b.toString();
    }

    static final String[] LB_TEXT = {"a", "b", "x", "1", " ", "\n", "A", "ab", "aab", "xa"};

    static String lbText() {
        StringBuilder b = new StringBuilder();
        for (int i = rng.nextInt(10); i > 0; i--) {
            b.append(pick(LB_TEXT));
        }
        return b.toString();
    }

    static final String[] NAMES = {"Lu", "Ll", "Lt", "Lm", "Lo", "L", "LC", "M", "Mn", "Nd", "N", "P", "Pd", "Sc", "S", "Zs", "Z", "Cc", "Cn", "C",
        "Upper", "Lower", "Alpha", "Digit", "Alnum", "Punct", "Graph", "Print", "Blank", "Cntrl", "XDigit", "Space", "ASCII",
        "javaLowerCase", "javaUpperCase", "javaTitleCase", "javaWhitespace", "javaMirrored", "javaLetter", "javaDigit", "javaLetterOrDigit",
        "javaAlphabetic", "javaIdeographic", "javaDefined", "javaIdentifierIgnorable", "javaISOControl", "javaJavaIdentifierPart",
        "javaJavaIdentifierStart", "javaUnicodeIdentifierPart", "javaUnicodeIdentifierStart", "javaSpaceChar",
        "IsAlphabetic", "IsIdeographic", "IsLetter", "IsLowercase", "IsUppercase", "IsTitlecase", "IsPunctuation", "IsControl",
        "IsWhite_Space", "IsWhiteSpace", "IsDigit", "IsHex_Digit", "IsHexDigit", "IsJoin_Control", "IsNoncharacter_Code_Point", "IsAssigned",
        "IsEmoji", "IsEmoji_Presentation", "IsEmoji_Modifier", "IsEmoji_Modifier_Base", "IsEmoji_Component", "IsExtended_Pictographic",
        "IsWord", "IsAlnum", "IsBlank", "IsGraph", "IsPrint", "IsAlpha", "IsPunct", "IsLu", "IsLl", "IsL", "IsMn", "IsSc",
        "IsLatin", "IsGreek", "IsCyrillic", "IsHan", "IsCommon", "IsInherited", "IsArabic", "IsHiragana", "IsDeseret", "IsLATIN",
        "InBasicLatin", "InGreek", "InLatin-1Supplement", "InCJKUnifiedIdeographs", "InGeneralPunctuation", "InHighSurrogates", "InEmoticons",
        "sc=Latin", "script=Greek", "blk=BasicLatin", "block=Basic_Latin", "gc=Lu", "gc=Ll", "general_category=Nd", "gc=L", "gc=LC"};

    static final int[] FLAG_SETS = {0, Pattern.CASE_INSENSITIVE, Pattern.CASE_INSENSITIVE | Pattern.UNICODE_CASE,
        Pattern.UNICODE_CHARACTER_CLASS, Pattern.UNICODE_CHARACTER_CLASS | Pattern.CASE_INSENSITIVE};

    static String esc(String s) {
        if (s == null) {
            return "null";
        }
        StringBuilder b = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c < 0x20 || c > 0x7e) {
                b.append("\\u").append(Integer.toHexString(0x10000 | c).substring(1));
            } else {
                b.append(c);
            }
        }
        return b.append('"').toString();
    }

    static String problem(Throwable t) {
        if (t instanceof PatternSyntaxException e) {
            return "!! PatternSyntaxException " + esc(e.getMessage()) + " desc=" + esc(e.getDescription()) + " index=" + e.getIndex();
        }
        return "!! " + t.getClass().getName() + ": " + esc(t.getMessage());
    }

    static String groups(Matcher m) {
        StringBuilder b = new StringBuilder();
        b.append(m.start()).append('-').append(m.end()).append(' ').append(esc(m.group()));
        for (int g = 1; g <= m.groupCount(); g++) {
            b.append(" | ").append(g).append(':').append(m.start(g)).append('-').append(m.end(g));
        }
        return b.toString();
    }

    static void lookBehind() {
        String body = lbAlt(0);
        String re = (rng.chance(30) ? lbAtom(2) : "") + (rng.chance(50) ? "(?<=" : "(?<!") + body + ")" + (rng.chance(40) ? lbAtom(3) : "");
        Out.op("look-behind " + esc(re));
        Pattern p;
        try {
            p = Pattern.compile(re);
            Out.val("ok groups=" + p.matcher("").groupCount());
        } catch (Throwable t) {
            Out.line("  " + problem(t));
            return;
        }
        String in = lbText();
        Out.op("  find all on " + esc(in));
        try {
            Matcher m = p.matcher(in);
            StringBuilder b = new StringBuilder();
            int n = 0;
            while (m.find() && n++ < 30) {
                b.append('{').append(groups(m)).append('}');
            }
            Out.val(b + " hitEnd=" + m.hitEnd());
        } catch (Throwable t) {
            Out.line("  " + problem(t));
        }
    }

    // Group loops: counted loops over capture groups (which the JVM freezes
    // once past their minimum), zero-length bodies, outer loops of every
    // kind, look-behind placed before and after supplementary characters.
    static final String[] Q_INNER = {"a", "a", "a", "b", "[ab]", "[ab]", "\\b", "(?=a)", "(?=(a))", "a|b", "ab", "a?", "\\B", "\\b?", "$", "\\w", ""};

    static final String[] Q_COUNT = {"*", "+", "?", "{1,2}", "{0,3}", "{2}", "{2,}", "{1,3}", "{0,}", "{0}", "{0,1}"};

    static String qLoop() {
        String c = pick(Q_COUNT);
        int m = rng.nextInt(5);
        String suffix = m == 1 ? "?" : m == 2 ? "+" : "";
        String inner = pick(Q_INNER);
        String grp = rng.chance(75) ? "(" + inner + ")" : "(?:" + (rng.chance(40) ? "(" + inner + ")" : inner) + ")";
        return grp + c + suffix;
    }

    static String qSeq() {
        StringBuilder b = new StringBuilder();
        for (int i = 1 + rng.nextInt(2); i > 0; i--) {
            b.append(qLoop());
            if (rng.chance(40)) {
                b.append(pick(new String[]{"b", "a", "x", "c?", "\\b"}));
            }
        }
        return b.toString();
    }

    static final String[] Q_TEXT = {"a", "b", "x", "c", " ", "\n", "ab", "aab", "\uD835\uDC00", "\u0301", "\uD83D\uDE00", String.valueOf((char) 0xD835)};

    static final String[] Q_OUTER = {"(?:%s)*", "(?:%s)+", "(?:%s)*+", "(?>%s)*", "(?:%s){2,3}", "(?:(?=%s)a+b)*", "(?:%s)*?b", "(?:%s)++", "%s", "(?:%s|c)*", "(?:(?>%s))*"};

    static final String[] Q_ITER = {"{1,2}", "{0,3}", "{2,}", "+", "*", "{1,3}?", "{2,3}", "{0,2}+", "{1,2}?", "{3}", "?"};

    /** The shape the JVM freezes: a group loop inside an outer loop. */
    static String qFocus() {
        String x = pick(new String[]{"a", "a", "[ab]", "ab", "a|b", "a?"});
        String in = "(" + x + ")" + pick(Q_ITER);
        if (rng.chance(30)) {
            in = in + "(" + pick(new String[]{"b", "a", "c?"}) + ")" + pick(Q_ITER);
        }
        return String.format(pick(Q_OUTER), in + pick(new String[]{"", "b", "c?", "b?", "a"}));
    }

    static void quirk() {
        String body = qSeq();
        String re;
        boolean focus = rng.chance(50);
        switch (focus ? 99 : rng.nextInt(7)) {
            case 99: re = qFocus(); break;
            case 0: re = "(?:" + body + ")*"; break;
            case 1: re = "(?:" + body + "b)*+"; break;
            case 2: re = "(?>" + body + ")b?"; break;
            case 3: re = "(?:(?=" + body + ")a+b)*"; break;
            case 4: re = "(?:" + body + "){1,3}?b"; break;
            case 5: re = (rng.chance(50) ? "(?<=" : "(?<!") + body + ")" + pick(new String[]{"", "\\w", "[ab]", "\\b"}); break;
            default: re = body; break;
        }
        if (focus) {
            re = re.length() > 0 ? re : "a";
        } else if (rng.chance(25)) {
            re = pick(new String[]{"\uD835\uDC00", "\uD83D\uDE00", "\\x{1F600}"}) + re;
        } else if (rng.chance(10)) {
            re = re + pick(new String[]{"\uD835\uDC00", "\uD83D\uDE00"});
        }
        Out.op("group loop " + esc(re));
        Pattern p;
        try {
            p = Pattern.compile(re);
            Out.val("ok groups=" + p.matcher("").groupCount());
        } catch (Throwable t) {
            Out.line("  " + problem(t));
            return;
        }
        StringBuilder in = new StringBuilder();
        boolean runs = focus || rng.chance(75);
        for (int i = rng.nextInt(9); i > 0; i--) {
            in.append(runs ? pick(focus ? new String[]{"aab", "aaab", "ab", "aaa", "aa", "b", "ab", "aabb"} : new String[]{"a", "aa", "ab", "b", "aab", "aaa", "c"}) : pick(Q_TEXT));
        }
        String text = in.toString();
        Out.op("  find all on " + esc(text));
        try {
            Matcher m = p.matcher(text);
            StringBuilder b = new StringBuilder();
            int n = 0;
            while (m.find() && n++ < 30) {
                b.append('{').append(groups(m)).append('}');
            }
            Out.val(b + " hitEnd=" + m.hitEnd());
        } catch (Throwable t) {
            Out.line("  " + problem(t));
        }
    }

    static void property() {
        String name = pick(NAMES);
        int fl = FLAG_SETS[rng.nextInt(FLAG_SETS.length)];
        Out.op("property " + name + " flags=" + fl);
        Pattern p;
        try {
            p = Pattern.compile("\\p{" + name + "}", fl);
        } catch (Throwable t) {
            Out.line("  " + problem(t));
            return;
        }
        StringBuilder sb = new StringBuilder();
        Matcher m = p.matcher(sb);
        long h = 0xcbf29ce484222325L;
        int count = 0;
        for (int cp = 0; cp <= 0xE01FF; cp++) {
            if (cp == 0x20000) {
                cp = 0xE0000;
            }
            if (cp >= 0xD800 && cp <= 0xDFFF) {
                continue;
            }
            sb.setLength(0);
            sb.appendCodePoint(cp);
            m.reset(sb);
            boolean in = m.matches();
            if (in) {
                count++;
            }
            h = (h ^ (in ? 1 : 0)) * 0x100000001b3L;
        }
        Out.val("count=" + count + " hash=" + Long.toHexString(h));
    }

    static final String[] API_RE = {"a+", "a*", "b$", "^a", "\\Za", "a\\z", "(?m)^b", "(?m)b$", "a\\b", "\\bb", "x?", "(a)(b)?", "(?<n>a)|b", "a|ab", "ab|a",
        "(?=a)", "(?<=a)b", "a(?!b)", "$", "^", "\\G", "a{2}", "[ab]+?b"};

    static final String[] API_TEXT = {"", "a", "b", "ab", "aab", "ba", "a\n", "b\n", "a\nb", "\nb", "aaa", "abab", "xa", "ab\r\n"};

    static void api() {
        String re = pick(API_RE);
        String in = pick(API_TEXT);
        Pattern p = Pattern.compile(re);
        Out.op("matcher " + esc(re) + " on " + esc(in));
        Matcher m = p.matcher(in);
        StringBuilder b = new StringBuilder();
        b.append(esc(m.toString()));
        boolean ok = m.matches();
        b.append(" matches=").append(ok).append(" hit=").append(m.hitEnd()).append(" req=").append(m.requireEnd());
        m.reset();
        ok = m.lookingAt();
        b.append(" lookingAt=").append(ok).append(" hit=").append(m.hitEnd()).append(" req=").append(m.requireEnd()).append(' ').append(esc(m.toString()));
        m.reset();
        int n = 0;
        while (m.find() && n++ < 8) {
            b.append(" find=").append(m.start()).append('-').append(m.end()).append(" hit=").append(m.hitEnd()).append(" req=").append(m.requireEnd());
        }
        b.append(" last hit=").append(m.hitEnd()).append(" req=").append(m.requireEnd()).append(' ').append(esc(m.toString()));
        int s = rng.nextInt(in.length() + 1);
        int e = s + rng.nextInt(in.length() - s + 1);
        m.reset();
        m.region(s, e);
        b.append(" region(").append(s).append(',').append(e).append(") ").append(esc(m.toString()));
        b.append(" find=").append(m.find()).append(" hit=").append(m.hitEnd()).append(" req=").append(m.requireEnd());
        b.append(" regionStart=").append(m.regionStart()).append(" regionEnd=").append(m.regionEnd());
        Out.val(b);
        Out.op("  nulls " + esc(re));
        StringBuilder c = new StringBuilder();
        try {
            p.matcher(null);
            c.append("matcher ok ");
        } catch (Throwable t) {
            c.append("matcher ").append(t.getClass().getName()).append(' ');
        }
        try {
            p.split(null);
            c.append("split ok ");
        } catch (Throwable t) {
            c.append("split ").append(t.getClass().getName()).append(' ');
        }
        try {
            Pattern.compile(null);
            c.append("compile ok ");
        } catch (Throwable t) {
            c.append("compile ").append(t.getClass().getName()).append(' ');
        }
        try {
            m.reset();
            m.find();
            m.replaceAll((String) null);
            c.append("replaceAll ok");
        } catch (Throwable t) {
            c.append("replaceAll ").append(t.getClass().getName());
        }
        Out.val(c);
    }

    public static void main(String[] args) {
        Rng master = new Rng(Long.parseLong(args[0]));
        int count = Integer.parseInt(args[1]);
        for (int i = 0; i < count; i++) {
            rng = new Rng(master.nextLong());
            int k = rng.nextInt(100);
            if (k < 55) {
                lookBehind();
            } else if (k < 68) {
                quirk();
            } else if (k < 78) {
                property();
            } else {
                api();
            }
        }
        Out.flush();
    }
}
