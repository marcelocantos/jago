package gen.regex;

import gen.common.Out;
import gen.common.Rng;
import java.util.function.Supplier;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.regex.PatternSyntaxException;

/**
 * java.util.regex (round 3, finding 4): patterns drawn from a grammar of
 * Java's regex syntax (literals and escapes, classes with ranges, negation,
 * union and intersection, predefined and POSIX and Unicode property
 * classes, anchors and boundaries, groups of every kind, named groups and
 * back references, lookaround, atomic groups, greedy, lazy and possessive
 * quantifiers, alternation, inline flags and quoting), some of them
 * malformed, compiled with random flags and applied to random text by
 * every modelled Pattern, Matcher, MatchResult and String regex member:
 * matches, lookingAt, find from every position, regions, groups and their
 * positions, hitEnd, replacement strings with group references (and bad
 * ones), replacement functions, appendReplacement and appendTail, split
 * with every limit, quote and quoteReplacement. Exceptions print their
 * class and message, so the PatternSyntaxException's description, index
 * and caret are compared too.
 *
 * The text and the patterns include supplementary characters and lone
 * surrogates: positions are UTF-16 indexes, and a match can begin inside
 * a pair. The runtime refuses the named-character escape, the grapheme
 * escapes and CANON_EQ (D80), which a refusal program checks; the
 * generator does not draw them.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static final String[] CHARS = {"a", "b", "c", "A", "B", "x", "1", "2", "0", " ", "-", "_", ".", ",", "\n", "\r", "\t",
        "é", "É", "ß", "İ", "ı", "i", "I", "Σ", "σ", "ς", "ǅ", "Ω", "Д", "д", "日", "١", "٣", " ", " ", "\u0085",
        "́", "$", "\\", "(", ")", "[", "]", "{", "}", "|", "*", "+", "?", "^", "#", "k", "K", "K", "ſ", "s", "S",
        "\ud83d\ude00", "\ud835\udc00", "\ud83d\ude00".substring(0, 1), "\ud83d\ude00".substring(1), "\ud801\udc00", "\ud801\udc28"};

    static final String[] COMMON = {"a", "b", "x", "1", " ", ".", "\\d", "\\w", "\\s", "\\W", "[abc]", "[^a]", "[a-c]", "^", "$", "\\b",
        "A", "-", "\\.", "[ab]+", "a*", "b?", "x+", "\\n", "[\\s\\d]"};

    static final String[] EASY = {"a", "b", "c", "x", "A", "B", "1", "2", " ", "-", "_", ".", "\n", "aa", "ab", "ba", "x1"};

    static final String[] ATOMS = {"a", "b", "c", "x", "1", " ", ".", "\\.", "\\d", "\\D", "\\w", "\\W", "\\s", "\\S", "\\b", "\\B",
        "\\h", "\\H", "\\v", "\\V", "\\R", "\\t", "\\n", "\\x41", "\\u00e9", "\\0101", "\\cA", "\\e", "\\f", "\\a", "\\$", "\\\\",
        "[abc]", "[^a]", "[a-c]", "[^a-c\\d]", "[a-z&&[^b]]", "[\\w&&[^\\d]]", "[a[bc]]", "[.]", "[\\]]", "[-a]", "[a-]",
        "\\p{Lu}", "\\p{Ll}", "\\p{L}", "\\p{N}", "\\p{Alpha}", "\\p{Digit}", "\\p{Alnum}", "\\p{Punct}", "\\p{Space}", "\\p{Upper}",
        "\\p{Lower}", "\\p{Graph}", "\\p{Print}", "\\p{Blank}", "\\p{Cntrl}", "\\p{XDigit}", "\\p{ASCII}", "\\P{L}", "\\p{IsLatin}",
        "\\p{IsGreek}", "\\p{IsCyrillic}", "\\p{javaLowerCase}", "\\p{javaUpperCase}", "\\p{javaWhitespace}", "\\p{IsAlphabetic}",
        "\\p{IsWhite_Space}", "\\p{Sc}", "\\p{Pd}", "\\p{Zs}", "\\p{Mn}", "\\p{IsLetter}", "\\p{IsDigit}", "\\p{general_category=Lu}",
        "^", "$", "\\A", "\\Z", "\\z", "\\G", "é", "ß", "Σ", "İ", "k", "K", "\\Qa.b\\E", "\\Q\\E",
        "\ud83d\ude00", "[\ud83d\ude00-\ud83d\ude03]", "\\x{1F600}", "\\uD83D\\uDE00", "\\uD83D", "[^\ud83d\ude00]", "\\p{So}", "\\p{Cs}",
        "\ud801\udc00", "[\\x{10400}-\\x{10428}]", "\\p{IsDeseret}", "\\p{InEmoticons}", "\\p{IsEmoji}"};

    static final String[] BAD = {"(", ")", "[", "[a-", "*a", "a{2,1}", "a{", "(?<1a>x)", "\\k<nope>", "\\9", "(?<n>a)(?<n>b)", "\\p{Nope}",
        "\\x{110000}", "[z-a]", "a**", "(?", "(?<=a+)b", "\\", "\\c", "\\Q", "{1}", "a{2147483648}", "\\u12", "[\\p{IsNope}]", "(?i", "x++++",
        "\\08", "\\x4"};

    static String pick(String[] a) {
        return a[rng.nextInt(a.length)];
    }

    static String atom(int depth) {
        int k = rng.nextInt(100);
        if (depth > 2 || k < 55) {
            return rng.chance(70) ? pick(COMMON) : pick(ATOMS);
        }
        if (k < 63) {
            return "(" + seq(depth + 1) + ")";
        }
        if (k < 68) {
            return "(?:" + seq(depth + 1) + ")";
        }
        if (k < 72) {
            return "(?<" + pick(new String[]{"g", "n", "w2"}) + ">" + seq(depth + 1) + ")";
        }
        if (k < 76) {
            return pick(new String[]{"(?=", "(?!", "(?<=", "(?<!", "(?>"}) + seq(depth + 1) + ")";
        }
        if (k < 80) {
            return pick(new String[]{"(?i)", "(?-i)", "(?m)", "(?s)", "(?u)", "(?d)", "(?x)", "(?i:", "(?is)", "(?im-s)", "(?U)"})
                + (rng.chance(50) ? "" : seq(depth + 1) + (rng.chance(80) ? "" : ")"));
        }
        if (k < 84) {
            return pick(new String[]{"\\1", "\\2", "\\k<g>", "\\k<n>"});
        }
        if (k < 92) {
            return seq(depth + 1) + "|" + seq(depth + 1);
        }
        return "(" + seq(depth + 1) + ")" + quant();
    }

    static String quant() {
        String q = pick(new String[]{"*", "+", "?", "{2}", "{0,2}", "{1,}", "{0}", "{3,5}"});
        int k = rng.nextInt(10);
        return k < 2 ? q + "?" : k < 3 ? q + "+" : q;
    }

    static String seq(int depth) {
        StringBuilder b = new StringBuilder();
        for (int i = rng.nextInt(depth == 0 ? 3 : 2); i >= 0; i--) {
            String a = atom(depth);
            b.append(a);
            if (rng.chance(30) && !a.startsWith("(?") && !a.equals("^") && !a.equals("$")) {
                b.append(quant());
            }
        }
        return b.toString();
    }

    static String pattern() {
        if (rng.chance(4)) {
            return pick(BAD);
        }
        return seq(0);
    }

    static String text() {
        StringBuilder b = new StringBuilder();
        for (int i = rng.nextInt(12); i > 0; i--) {
            b.append(rng.chance(75) ? pick(EASY) : pick(CHARS));
        }
        return b.toString();
    }

    static final int[] FLAGS = {Pattern.CASE_INSENSITIVE, Pattern.MULTILINE, Pattern.DOTALL, Pattern.UNICODE_CASE, Pattern.COMMENTS,
        Pattern.LITERAL, Pattern.UNIX_LINES, Pattern.UNICODE_CHARACTER_CLASS};

    static int flags() {
        int f = 0;
        for (int x : FLAGS) {
            if (rng.chance(15)) {
                f |= x;
            }
        }
        return f;
    }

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

    static String arr(String[] a) {
        StringBuilder b = new StringBuilder("[");
        for (int i = 0; i < a.length; i++) {
            b.append(i == 0 ? "" : ", ").append(esc(a[i]));
        }
        return b.append(']').toString();
    }

    static void r(String what, Supplier<Object> s) {
        Out.op(what);
        try {
            Object v = s.get();
            Out.val(v instanceof String ? esc((String) v) : v);
        } catch (PatternSyntaxException e) {
            Out.line("  !! PatternSyntaxException " + esc(e.getMessage()) + " desc=" + esc(e.getDescription()) + " index=" + e.getIndex());
        } catch (Throwable t) {
            Out.line("  !! " + t.getClass().getName() + ": " + esc(t.getMessage()));
        }
    }

    /** The groups of the current match: each group's text and span, by number and by name. */
    static String groups(Matcher m) {
        StringBuilder b = new StringBuilder();
        b.append(m.start()).append('-').append(m.end()).append(' ').append(esc(m.group()));
        for (int g = 1; g <= m.groupCount(); g++) {
            b.append(" | ").append(g).append(':').append(m.start(g)).append('-').append(m.end(g)).append(' ').append(esc(m.group(g)));
        }
        for (String n : new String[]{"g", "n", "w2"}) {
            try {
                String g = n + ":" + m.start(n) + "-" + m.end(n) + " " + esc(m.group(n));
                b.append(" | ").append(g);
            } catch (IllegalArgumentException e) {
                // no such group
            }
        }
        return b.toString();
    }

    static String replacement() {
        return pick(new String[]{"", "x", "<$0>", "$1", "${g}", "[$2]", "\\$", "\\\\", "$", "$9", "${nope}", "a\\b", "$1$1", "${n}-", "\\"});
    }

    public static void main(String[] args) {
        Rng master = new Rng(Long.parseLong(args[0]));
        int count = Integer.parseInt(args[1]);
        for (int i = 0; i < count; i++) {
            // Each case draws from its own generator, so that a case whose
            // outcome differs does not shift the cases after it.
            rng = new Rng(master.nextLong());
            String re = pattern();
            int fl = flags();
            String in = text();
            String desc = esc(re) + " flags=" + fl + " on " + esc(in);
            Pattern p;
            Out.op("compile " + i + " " + desc);
            try {
                p = rng.chance(50) && fl == 0 ? Pattern.compile(re) : Pattern.compile(re, fl);
                Out.val("pattern=" + esc(p.pattern()) + " flags=" + p.flags() + " toString=" + esc(p.toString()) + " groups=" + p.matcher("").groupCount());
            } catch (PatternSyntaxException e) {
                Out.line("  !! PatternSyntaxException " + esc(e.getMessage()) + " desc=" + esc(e.getDescription()) + " index=" + e.getIndex());
                continue;
            } catch (Throwable t) {
                Out.line("  !! " + t.getClass().getName() + ": " + esc(t.getMessage()));
                continue;
            }
            final Pattern pat = p;
            int ops = 1 + rng.nextInt(4);
            for (int k = 0; k < ops; k++) {
                switch (rng.nextInt(16)) {
                    case 0 -> r("matches", () -> {
                        Matcher m = pat.matcher(in);
                        boolean ok = m.matches();
                        return ok + (ok ? " " + groups(m) : "") + " hitEnd=" + m.hitEnd();
                    });
                    case 1 -> r("lookingAt", () -> {
                        Matcher m = pat.matcher(in);
                        boolean ok = m.lookingAt();
                        return ok + (ok ? " " + groups(m) : "") + " hitEnd=" + m.hitEnd();
                    });
                    case 2, 3 -> r("find all", () -> {
                        Matcher m = pat.matcher(in);
                        StringBuilder b = new StringBuilder();
                        int n = 0;
                        while (m.find() && n++ < 40) {
                            b.append('{').append(groups(m)).append('}');
                        }
                        return b + " hitEnd=" + m.hitEnd();
                    });
                    case 4 -> {
                        int from = rng.between(-1, in.length() + 1);
                        r("find(" + from + ")", () -> {
                            Matcher m = pat.matcher(in);
                            boolean ok = m.find(from);
                            StringBuilder b = new StringBuilder().append(ok);
                            if (ok) {
                                b.append(' ').append(groups(m));
                                if (m.find()) {
                                    b.append(" then ").append(groups(m));
                                }
                            }
                            return b.toString();
                        });
                    }
                    case 5 -> {
                        int s = rng.between(-1, in.length() + 1), e = rng.between(-1, in.length() + 1);
                        r("region(" + s + "," + e + ")", () -> {
                            Matcher m = pat.matcher(in).region(s, e);
                            StringBuilder b = new StringBuilder();
                            b.append("matches=").append(m.matches());
                            m.reset();
                            m.region(s, e);
                            b.append(" lookingAt=").append(m.lookingAt());
                            m.region(s, e);
                            int n = 0;
                            while (m.find() && n++ < 20) {
                                b.append(" {").append(groups(m)).append('}');
                            }
                            return b.toString();
                        });
                    }
                    case 6 -> {
                        String rep = replacement();
                        r("replaceAll " + esc(rep), () -> pat.matcher(in).replaceAll(rep));
                    }
                    case 7 -> {
                        String rep = replacement();
                        r("replaceFirst " + esc(rep), () -> pat.matcher(in).replaceFirst(rep));
                    }
                    case 8 -> r("replaceAll(fn)", () -> pat.matcher(in).replaceAll(mr -> mr.start() + ":" + mr.end() + ":" + mr.group() + ";"));
                    case 9 -> {
                        String rep = replacement();
                        r("appendReplacement " + esc(rep), () -> {
                            Matcher m = pat.matcher(in);
                            StringBuilder sb = new StringBuilder();
                            int n = 0;
                            while (m.find() && n++ < 20) {
                                m.appendReplacement(sb, rep);
                                sb.append('|');
                            }
                            return m.appendTail(sb).toString();
                        });
                    }
                    case 10 -> {
                        int limit = rng.between(-2, 4);
                        r("split " + limit, () -> arr(rng.chance(50) ? pat.split(in, limit) : limit == 0 ? pat.split(in) : pat.split(in, limit)));
                    }
                    case 11 -> {
                        int limit = rng.between(-2, 4);
                        r("String.split " + limit, () -> arr(limit == 0 && rng.chance(50) ? in.split(re) : in.split(re, limit)));
                    }
                    case 12 -> r("String.matches/replaceAll/replaceFirst", () -> in.matches(re) + " " + esc(in.replaceAll(re, "<$0>")) + " " + esc(in.replaceFirst(re, "_")));
                    case 13 -> r("quote", () -> {
                        String q = Pattern.quote(in);
                        return esc(q) + " " + Pattern.matches(q, in) + " " + esc(Matcher.quoteReplacement(in));
                    });
                    case 14 -> r("Pattern.matches", () -> Pattern.matches(re, in));
                    default -> r("reset(input) and states", () -> {
                        Matcher m = pat.matcher(in);
                        StringBuilder b = new StringBuilder();
                        try {
                            m.group();
                        } catch (IllegalStateException e) {
                            b.append("before: ").append(e.getMessage());
                        }
                        String other = text();
                        m.reset(other);
                        b.append(" on ").append(esc(other)).append(": ").append(m.find());
                        try {
                            b.append(' ').append(m.start(m.groupCount() + 1));
                        } catch (IndexOutOfBoundsException e) {
                            b.append(' ').append(e.getMessage());
                        } catch (IllegalStateException e) {
                            b.append(' ').append(e.getMessage());
                        }
                        try {
                            b.append(' ').append(m.group("nope"));
                        } catch (IllegalArgumentException | IllegalStateException e) {
                            b.append(' ').append(e.getClass().getSimpleName()).append(' ').append(e.getMessage());
                        }
                        b.append(" reset: ").append(m.reset().find());
                        return b.toString();
                    });
                }
            }
        }
        Out.flush();
    }
}
