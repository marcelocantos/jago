package gen.strings;

import gen.common.Out;
import gen.common.Rng;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.List;
import java.util.Locale;
import java.util.function.Supplier;

/**
 * String, StringBuilder, StringBuffer, CharSequence and Character over
 * text with ASCII, Latin-1, Greek, Cyrillic, CJK, special casing (ß, İ,
 * ı, final sigma, titlecase digraphs, ligatures), supplementary
 * characters and lone surrogates; every method with in-range and
 * out-of-range indexes; Character's classification and conversion of
 * code units and code points across the Unicode ranges.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;
    static final String[] strs = new String[6];
    static final StringBuilder[] sbs = new StringBuilder[3];
    static final StringBuffer[] sbfs = new StringBuffer[2];

    static final String[] PIECES = {"a", "b", "Z", " ", "\t", "\n", "  ", "0", "9", "-", ".", ",", "ab", "AB", "aB", "Hello", "world",
        "é", "É", "ß", "ẞ", "İ", "ı", "i", "I", "Σ", "σ", "ς", "ΑΣ", "ǅ", "ǆ", "Ǆ", "ﬁ", "ŉ", "Ω", "ω", "Д", "д", "日本", "語",
        "😀", "𝐀", "😀".substring(0, 1), "😀".substring(1), "\u0000", " ", " ", "​", "　", "\\n", "\\t", "\\\\", "\\u0041", "\\'", "\\s", "\\0",
        "%", "$", "\\", "[", ".*", "a.c", "x|y"};

    static void r(String what, Supplier<Object> s) {
        Out.op(what);
        try {
            Out.val(s.get());
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static String esc(String s) {
        StringBuilder b = new StringBuilder("\"");
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            if (c < 0x20 || c > 0x7e) {
                b.append("\\u").append(String.format("%04x", (int) c));
            } else {
                b.append(c);
            }
        }
        return b.append('"').toString();
    }

    static Object show(Object v) {
        if (v instanceof String) {
            return esc((String) v);
        }
        if (v instanceof Character) {
            return "'" + esc(String.valueOf((char) (Character) v)) + "'";
        }
        if (v instanceof String[]) {
            StringBuilder b = new StringBuilder("[");
            for (String x : (String[]) v) {
                b.append(esc(x)).append(' ');
            }
            return b.append(']').toString();
        }
        return v;
    }

    static void rs(String what, Supplier<Object> s) {
        r(what, () -> show(s.get()));
    }

    static String newStr() {
        int k = rng.nextInt(100);
        if (k < 5) {
            return "";
        }
        StringBuilder b = new StringBuilder();
        int n = rng.between(1, k < 80 ? 4 : 10);
        for (int i = 0; i < n; i++) {
            b.append(PIECES[rng.nextInt(PIECES.length)]);
        }
        return b.toString();
    }

    static int idx(int len) {
        int k = rng.nextInt(100);
        if (k < 80) {
            return rng.between(0, len);
        }
        int[] edge = {-1, len + 1, Integer.MIN_VALUE, Integer.MAX_VALUE, -5, len + 5};
        return edge[rng.nextInt(edge.length)];
    }

    static int slot() {
        return rng.nextInt(6);
    }

    static char ch() {
        int k = rng.nextInt(100);
        if (k < 40) {
            return (char) rng.between(0x20, 0x7e);
        }
        if (k < 60) {
            return (char) rng.between(0, 0x2ff);
        }
        if (k < 75) {
            char[] special = {'ß', 'İ', 'ı', 'Σ', 'ς', 'ǅ', 'ﬁ', 'ŉ', '\uD83D', '\uDE00', ' ', ' ', ' ', ' ', '\u0085', '\u001C', '\u000B', '٣', '۵', '१', 'Ⅻ', '½', '²', '０', 'Ａ'};
            return special[rng.nextInt(special.length)];
        }
        return (char) rng.nextInt(0x10000);
    }

    static int cp() {
        int k = rng.nextInt(100);
        if (k < 60) {
            return ch();
        }
        if (k < 85) {
            int[] special = {0x1F600, 0x1D400, 0x10400, 0x10428, 0x1E900, 0x1E922, 0x10FFFF, 0x110000, -1, 0x1D7CE, 0x20000, 0xE0001, 0x1F1E6};
            return special[rng.nextInt(special.length)];
        }
        return rng.nextInt(0x110000);
    }

    static void opString() {
        String a = strs[slot()];
        String b = strs[slot()];
        int s = slot();
        int i = idx(a.length());
        int j = idx(a.length());
        switch (rng.nextInt(64)) {
            case 0: r(esc(a) + ".length/isEmpty/isBlank/hashCode", () -> a.length() + " " + a.isEmpty() + " " + a.isBlank() + " " + a.hashCode()); break;
            case 1: rs(esc(a) + ".charAt(" + i + ")", () -> a.charAt(i)); break;
            case 2: r(esc(a) + ".codePointAt(" + i + ")", () -> a.codePointAt(i)); break;
            case 3: r(esc(a) + ".codePointCount(" + i + ", " + j + ")", () -> a.codePointCount(i, j)); break;
            case 4: r(esc(a) + ".offsetByCodePoints(" + i + ", " + (j - i) + ")", () -> a.offsetByCodePoints(i, j - i)); break;
            case 5: r(esc(a) + ".compareTo(" + esc(b) + ")", () -> Integer.signum(a.compareTo(b)) + " " + a.compareTo(b) + " " + a.compareToIgnoreCase(b) + " " + String.CASE_INSENSITIVE_ORDER.compare(a, b)); break;
            case 6: r(esc(a) + ".equals(" + esc(b) + ")", () -> a.equals(b) + " " + a.equalsIgnoreCase(b) + " " + a.contentEquals(b) + " " + a.contentEquals(new StringBuilder(b))); break;
            case 7: rs(esc(a) + ".concat(" + esc(b) + ") -> " + s, () -> strs[s] = cut(a.concat(b))); break;
            case 8: r(esc(a) + ".contains/startsWith/endsWith(" + esc(b) + ")", () -> a.contains(b) + " " + a.startsWith(b) + " " + a.endsWith(b) + " " + a.startsWith(b, i)); break;
            case 9: r(esc(a) + ".indexOf(" + esc(b) + ")", () -> a.indexOf(b) + " " + a.indexOf(b, i) + " " + a.lastIndexOf(b) + " " + a.lastIndexOf(b, i)); break;
            case 10: {
                int c = cp();
                r(esc(a) + ".indexOf(" + c + ")", () -> a.indexOf(c) + " " + a.indexOf(c, i) + " " + a.lastIndexOf(c) + " " + a.lastIndexOf(c, i));
                break;
            }
            case 11: rs(esc(a) + ".substring(" + i + ")", () -> a.substring(i)); break;
            case 12: rs(esc(a) + ".substring(" + i + ", " + j + ") -> " + s, () -> strs[s] = a.substring(i, j)); break;
            case 13: rs(esc(a) + ".subSequence(" + i + ", " + j + ")", () -> a.subSequence(i, j).toString()); break;
            case 14: rs(esc(a) + ".toLowerCase(ROOT) -> " + s, () -> sigmaRefused(a) ? "(refused)" : (strs[s] = a.toLowerCase(Locale.ROOT))); break;
            case 15: rs(esc(a) + ".toUpperCase(ROOT) -> " + s, () -> strs[s] = cut(a.toUpperCase(Locale.ROOT))); break;
            case 16: rs(esc(a) + ".toLowerCase()/toUpperCase()", () -> (sigmaRefused(a) ? "(refused)" : a.toLowerCase()) + "|" + a.toUpperCase()); break;
            case 17: {
                // Turkish, Azeri and Lithuanian case mapping is refused by the
                // runtime (UnsupportedOperationException), so not generated.
                Locale[] ls = {Locale.ROOT, Locale.ENGLISH, Locale.US, Locale.GERMAN, Locale.of("el"), Locale.FRENCH};
                Locale l = ls[rng.nextInt(ls.length)];
                rs(esc(a) + ".toUpperCase/toLowerCase(" + l + ")", () -> a.toUpperCase(l) + "|" + (sigmaRefused(a) ? "(refused)" : a.toLowerCase(l)));
                break;
            }
            case 18: rs(esc(a) + ".trim/strip/stripLeading/stripTrailing", () -> a.trim() + "|" + a.strip() + "|" + a.stripLeading() + "|" + a.stripTrailing()); break;
            case 19: {
                int n0 = rng.chance(90) ? rng.between(-1, 4) : idx(10);
                // One char repeated 2^31 - 1 times is a real allocation (an
                // OutOfMemoryError at the heap's limit); longer text fails the
                // JDK's length check first.
                int n = n0 > 1000 && a.length() == 1 ? 1000 : n0;
                rs(esc(a) + ".repeat(" + n + ")", () -> a.repeat(n).length() > 200 ? "long " + a.repeat(n).length() : a.repeat(n));
                break;
            }
            case 20: {
                char x = ch(), y = ch();
                rs(esc(a) + ".replace('" + esc("" + x) + "', '" + esc("" + y) + "')", () -> a.replace(x, y));
                break;
            }
            case 21: rs(esc(a) + ".replace(" + esc(b) + ", \"X\") -> " + s, () -> strs[s] = cut(a.replace(b, "X"))); break;
            case 22: {
                String re = regex();
                if (!bmp(a)) {
                    break;
                }
                rs(esc(a) + ".replaceAll(" + esc(re) + ", \"<$0>\")", () -> cut(a.replaceAll(re, rng.chance(80) ? "<$0>" : "\\\\$")));
                break;
            }
            case 23: {
                String re = regex();
                if (!bmp(a)) {
                    break;
                }
                rs(esc(a) + ".replaceFirst(" + esc(re) + ", \"_\")", () -> a.replaceFirst(re, "_"));
                break;
            }
            case 24: {
                String re = regex();
                if (!bmp(a)) {
                    break;
                }
                rs(esc(a) + ".split(" + esc(re) + ")", () -> a.split(re));
                break;
            }
            case 25: {
                String re = regex();
                if (!bmp(a)) {
                    break;
                }
                int lim = rng.between(-1, 3);
                rs(esc(a) + ".split(" + esc(re) + ", " + lim + ")", () -> a.split(re, lim));
                break;
            }
            case 26: {
                String re = regex();
                if (!bmp(a)) {
                    break;
                }
                r(esc(a) + ".matches(" + esc(re) + ")", () -> a.matches(re));
                break;
            }
            case 27: rs("String.join(\",\", " + esc(a) + ", " + esc(b) + ")", () -> String.join(",", a, b) + "|" + String.join("--", List.of(a, b, a))); break;
            case 28: r(esc(a) + ".chars/codePoints", () -> Arrays.toString(a.chars().toArray()) + " " + Arrays.toString(a.codePoints().toArray())); break;
            case 29: r(esc(a) + ".toCharArray", () -> {
                char[] cs = a.toCharArray();
                return cs.length + " " + String.valueOf(cs).equals(a) + " " + new String(cs).equals(a) + " " + String.valueOf(cs, 0, cs.length / 2).length() + " " + String.copyValueOf(cs).length();
            }); break;
            case 30: {
                char[] cs = a.toCharArray();
                int off = idx(cs.length);
                int cnt = idx(cs.length);
                rs("String.valueOf(chars of " + esc(a) + ", " + off + ", " + cnt + ")", () -> String.valueOf(cs, off, cnt) + "|" + String.copyValueOf(cs, off, cnt) + "|" + new String(cs, off, cnt));
                break;
            }
            case 31: r(esc(a) + ".getBytes(UTF_8)", () -> Arrays.toString(a.getBytes(StandardCharsets.UTF_8)) + " " + Arrays.toString(a.getBytes())); break;
            case 32: {
                byte[] bs = a.getBytes(StandardCharsets.UTF_8);
                if (bs.length > 0 && rng.chance(50)) {
                    bs[rng.nextInt(bs.length)] = (byte) rng.between(-128, 127);
                }
                rs("new String(bytes of " + esc(a) + ")", () -> new String(bs, StandardCharsets.UTF_8) + "|" + new String(bs));
                break;
            }
            case 33: rs(esc(a) + ".lines", () -> a.lines().toList().toString()); break;
            case 34: {
                int n = rng.between(-3, 4);
                rs(esc(a) + ".indent(" + n + ")", () -> a.indent(n));
                break;
            }
            case 35: rs(esc(a) + ".stripIndent()", () -> a.stripIndent()); break;
            case 36: rs(esc(a) + ".translateEscapes()", () -> a.translateEscapes()); break;
            case 37: rs(esc(a) + ".intern/toString", () -> a.intern() + a.toString()); break;
            case 38: {
                int len = rng.between(-1, 5);
                boolean ic = rng.chance(50);
                r(esc(a) + ".regionMatches(" + ic + ", " + i + ", " + esc(b) + ", " + j + ", " + len + ")", () -> a.regionMatches(ic, i, b, Math.min(j, b.length() + 1), len) + " " + a.regionMatches(i, b, 0, len));
                break;
            }
            case 39: rs(esc(a) + ".transform(String::length)", () -> a.transform(String::length)); break;
            case 40: {
                double d = rng.nextDouble() * 100;
                long l = rng.nextLong();
                rs("String.valueOf primitives", () -> String.valueOf(d) + " " + String.valueOf((float) d) + " " + String.valueOf(l) + " " + String.valueOf(true) + " " + String.valueOf('c') + " " + String.valueOf(42) + " " + String.valueOf((Object) null));
                break;
            }
            case 41: rs("new String(" + esc(a) + ")", () -> new String(a) + "|" + new String() + "|" + new String(new char[] {'x', 'y'})); break;
            case 42: rs(esc(a) + ".newStr -> " + s, () -> strs[s] = newStr()); break;
            case 43: {
                StringBuilder b2 = sbs[rng.nextInt(3)];
                r(esc(a) + ".contentEquals(sb " + esc(b2.toString()) + ")", () -> a.contentEquals(b2) + " " + a.contains(b2));
                break;
            }
            default: opCharSequence(a, i);
        }
    }

    static void opCharSequence(String a, int i) {
        CharSequence cs = rng.chance(50) ? a : new StringBuilder(a);
        rs("CharSequence(" + esc(a) + ") charAt(" + i + ") length isEmpty", () -> cs.length() + " " + cs.isEmpty() + " " + cs.toString().equals(a) + " " + cs.charAt(i));
    }

    /**
     * The runtime refuses toLowerCase of text with both a capital sigma
     * and a supplementary character (the JDK's word-break rule for the
     * final sigma is not reproduced), so such text is not lowered here.
     */
    static boolean sigmaRefused(String s) {
        return s.indexOf('\u03A3') >= 0 && s.codePointCount(0, s.length()) != s.length();
    }

    /** Regex matching inside surrogate pairs belongs to the regex generator. */
    static boolean bmp(String s) {
        return s.codePointCount(0, s.length()) == s.length();
    }

    static String cut(String s) {
        return s.length() > 60 ? s.substring(0, 60) : s;
    }

    static String regex() {
        String[] res = {"a", "\\s+", ",", "\\.", "[aeiou]", "(?i)h", "", "x|y", "\\d", "\\b", "Σ|σ", "(?u)\\w+", "\\p{L}", "^", "$", ".", "\\W", "(a)(b)?"};
        return res[rng.nextInt(res.length)];
    }

    static void opBuilder() {
        int w = rng.nextInt(3);
        StringBuilder b = sbs[w];
        String t = strs[slot()];
        int i = idx(b.length());
        int j = idx(b.length());
        String name = "sb" + w + esc(b.toString());
        switch (rng.nextInt(40)) {
            case 0: rs(name + ".append(" + esc(t) + ")", () -> b.append(t).toString()); break;
            case 1: {
                char c = ch();
                rs(name + ".append(char " + (int) c + ")", () -> b.append(c).toString());
                break;
            }
            case 2: {
                int v = rng.nextInt(1000) - 500;
                long l = rng.nextLong() >> rng.nextInt(60);
                rs(name + ".append(int/long " + v + " " + l + ")", () -> b.append(v).append(l).toString());
                break;
            }
            case 3: {
                double d = (rng.nextDouble() - 0.5) * Math.pow(10, rng.between(-5, 10));
                rs(name + ".append(double/float " + d + ")", () -> b.append(d).append((float) d).append(rng.chance(50)).toString());
                break;
            }
            case 4: rs(name + ".append(Object/CharSequence " + esc(t) + ")", () -> b.append((Object) t).append((CharSequence) t).append((Object) null).toString()); break;
            case 5: {
                int s0 = idx(t.length()), e0 = idx(t.length());
                rs(name + ".append(" + esc(t) + ", " + s0 + ", " + e0 + ")", () -> b.append(t, s0, e0).toString());
                break;
            }
            case 6: rs(name + ".append(char[] of " + esc(t) + ")", () -> b.append(t.toCharArray()).toString()); break;
            case 7: {
                int c = cp();
                rs(name + ".appendCodePoint(" + c + ")", () -> b.appendCodePoint(c).toString());
                break;
            }
            case 8: rs(name + ".charAt(" + i + ")", () -> b.charAt(i)); break;
            case 9: rs(name + ".delete(" + i + ", " + j + ")", () -> b.delete(i, j).toString()); break;
            case 10: rs(name + ".deleteCharAt(" + i + ")", () -> b.deleteCharAt(i).toString()); break;
            case 11: r(name + ".indexOf(" + esc(t) + ")", () -> b.indexOf(t) + " " + b.indexOf(t, i) + " " + b.lastIndexOf(t)); break;
            case 12: {
                char c = ch();
                rs(name + ".insert(" + i + ", char " + (int) c + ")", () -> b.insert(i, c).toString());
                break;
            }
            case 13: rs(name + ".insert(" + i + ", " + esc(t) + ")", () -> b.insert(i, t).toString()); break;
            case 14: {
                int v = rng.nextInt(100);
                rs(name + ".insert(" + i + ", int/long/bool/double/Object)", () -> b.insert(i, v).insert(i, (long) v * 7).insert(i, true).insert(i, v / 3.0).insert(i, (Object) "o").toString());
                break;
            }
            case 15: rs(name + ".replace(" + i + ", " + j + ", " + esc(t) + ")", () -> b.replace(i, j, t).toString()); break;
            case 16: rs(name + ".reverse()", () -> b.reverse().toString()); break;
            case 17: {
                char c = ch();
                rs(name + ".setCharAt(" + i + ", " + (int) c + ")", () -> {
                    b.setCharAt(i, c);
                    return b.toString();
                });
                break;
            }
            case 18: {
                // A length near 2^31 is an OutOfMemoryError whose threshold is the
                // heap's, so it is not generated.
                int n = rng.chance(90) ? rng.between(0, b.length() + 3) : (rng.chance(50) ? -1 : Integer.MIN_VALUE);
                rs(name + ".setLength(" + n + ")", () -> {
                    b.setLength(n);
                    return b.toString();
                });
                break;
            }
            case 19: rs(name + ".substring(" + i + ")", () -> b.substring(i)); break;
            case 20: rs(name + ".substring(" + i + ", " + j + ")", () -> b.substring(i, j)); break;
            case 21: r(name + ".length/isEmpty/compareTo", () -> b.length() + " " + b.isEmpty() + " " + Integer.signum(b.compareTo(sbs[rng.nextInt(3)]))); break;
            case 22: r(name + ".chars", () -> Arrays.toString(b.chars().toArray())); break;
            case 23: {
                int cap = rng.chance(90) ? rng.between(0, 40) : -1;
                rs("new StringBuilder(" + cap + "/" + esc(t) + ") -> sb" + w, () -> {
                    sbs[w] = rng.chance(50) ? new StringBuilder(cap) : (rng.chance(50) ? new StringBuilder(t) : new StringBuilder((CharSequence) t));
                    return sbs[w].toString();
                });
                break;
            }
            case 24: if (b.length() > 80) {
                    rs(name + " trimmed", () -> b.delete(0, b.length() - 20).toString());
                    break;
                }
                rs(name + ".toString()", () -> b.toString());
                break;
            default: opBuffer(t);
        }
    }

    static void opBuffer(String t) {
        int w = rng.nextInt(2);
        StringBuffer b = sbfs[w];
        int i = idx(b.length());
        int j = idx(b.length());
        String name = "sbf" + w + esc(b.toString());
        switch (rng.nextInt(24)) {
            case 0: rs(name + ".append(" + esc(t) + ")", () -> b.append(t).toString()); break;
            case 1: rs(name + ".append(char/int/long/bool/double/float)", () -> b.append('c').append(7).append(8L).append(false).append(1.5).append(2.5f).toString()); break;
            case 2: rs(name + ".append(Object/CS/char[])", () -> b.append((Object) t).append((CharSequence) t).append(t.toCharArray()).toString()); break;
            case 3: {
                int s0 = idx(t.length()), e0 = idx(t.length());
                rs(name + ".append(" + esc(t) + ", " + s0 + ", " + e0 + ")", () -> b.append(t, s0, e0).toString());
                break;
            }
            case 4: {
                int c = cp();
                rs(name + ".appendCodePoint(" + c + ")", () -> b.appendCodePoint(c).toString());
                break;
            }
            case 5: rs(name + ".charAt(" + i + ")", () -> b.charAt(i)); break;
            case 6: rs(name + ".delete(" + i + ", " + j + ")", () -> b.delete(i, j).toString()); break;
            case 7: rs(name + ".deleteCharAt(" + i + ")", () -> b.deleteCharAt(i).toString()); break;
            case 8: r(name + ".indexOf(" + esc(t) + ")", () -> b.indexOf(t) + " " + b.indexOf(t, i) + " " + b.lastIndexOf(t)); break;
            case 9: rs(name + ".insert(" + i + ", " + esc(t) + ")", () -> b.insert(i, t).toString()); break;
            case 10: rs(name + ".insert(" + i + ", char/int/long/bool/double/Object)", () -> b.insert(i, 'q').insert(i, 3).insert(i, 4L).insert(i, true).insert(i, 0.25).insert(i, (Object) "o").toString()); break;
            case 11: rs(name + ".replace(" + i + ", " + j + ", " + esc(t) + ")", () -> b.replace(i, j, t).toString()); break;
            case 12: rs(name + ".reverse()", () -> b.reverse().toString()); break;
            case 13: rs(name + ".setCharAt(" + i + ")", () -> {
                b.setCharAt(i, 'w');
                return b.toString();
            }); break;
            case 14: {
                // A length near 2^31 is an OutOfMemoryError whose threshold is the
                // heap's, so it is not generated.
                int n = rng.chance(90) ? rng.between(0, b.length() + 3) : (rng.chance(50) ? -1 : Integer.MIN_VALUE);
                rs(name + ".setLength(" + n + ")", () -> {
                    b.setLength(n);
                    return b.toString();
                });
                break;
            }
            case 15: rs(name + ".substring(" + i + "/" + j + ")", () -> b.substring(i) + "|" + b.substring(i, j)); break;
            case 16: r(name + ".length/isEmpty/compareTo/chars", () -> b.length() + " " + b.isEmpty() + " " + Integer.signum(b.compareTo(sbfs[1 - w])) + " " + b.chars().count()); break;
            case 17: {
                int cap = rng.chance(90) ? rng.between(0, 40) : -1;
                rs("new StringBuffer(" + cap + "/" + esc(t) + ") -> sbf" + w, () -> {
                    sbfs[w] = rng.chance(34) ? new StringBuffer(cap) : (rng.chance(50) ? new StringBuffer(t) : (rng.chance(50) ? new StringBuffer((CharSequence) t) : new StringBuffer()));
                    return sbfs[w].toString();
                });
                break;
            }
            default:
                if (b.length() > 80) {
                    rs(name + " trimmed", () -> b.delete(0, b.length() - 20).toString());
                    break;
                }
                rs(name + ".toString()", () -> b.toString());
        }
    }

    static void opChar() {
        char c = ch();
        char d = ch();
        int p = cp();
        int radix = rng.chance(80) ? new int[] {2, 8, 10, 16, 36}[rng.nextInt(5)] : rng.between(-1, 40);
        String n = "'" + esc(String.valueOf(c)) + "'(" + (int) c + ")";
        switch (rng.nextInt(16)) {
            case 0: r(n + " is*", () -> Character.isLetter(c) + " " + Character.isDigit(c) + " " + Character.isLetterOrDigit(c) + " " + Character.isUpperCase(c) + " " + Character.isLowerCase(c) + " " + Character.isTitleCase(c) + " " + Character.isWhitespace(c) + " " + Character.isSpaceChar(c) + " " + Character.isISOControl(c)); break;
            case 1: r(n + " is* 2", () -> Character.isJavaIdentifierStart(c) + " " + Character.isJavaIdentifierPart(c) + " " + Character.isSurrogate(c) + " " + Character.isHighSurrogate(c) + " " + Character.isLowSurrogate(c) + " " + Character.isDefined(c) + " " + Character.getType(c)); break;
            case 2: r(n + " conversions", () -> (int) Character.toUpperCase(c) + " " + (int) Character.toLowerCase(c) + " " + Character.getNumericValue(c) + " " + Character.digit(c, radix) + " " + (int) Character.reverseBytes(c) + " " + Character.hashCode(c)); break;
            case 3: r(p + " code point is*", () -> Character.isLetter(p) + " " + Character.isDigit(p) + " " + Character.isLetterOrDigit(p) + " " + Character.isUpperCase(p) + " " + Character.isLowerCase(p) + " " + Character.isWhitespace(p) + " " + Character.isAlphabetic(p) + " " + Character.isDefined(p) + " " + Character.isISOControl(p) + " " + Character.getType(p)); break;
            case 4: r(p + " code point conversions", () -> Character.toUpperCase(p) + " " + Character.toLowerCase(p) + " " + Character.charCount(p)); break;
            case 5: rs(p + " toChars/toString", () -> new String(Character.toChars(p)) + "|" + Character.toString(p)); break;
            case 6: {
                int digit = rng.between(-2, 40);
                r("Character.forDigit(" + digit + ", " + radix + ")", () -> (int) Character.forDigit(digit, radix));
                break;
            }
            case 7: r(n + ".compare(" + (int) d + ")", () -> Integer.signum(Character.compare(c, d)) + " " + Character.compare(c, d) + " " + Character.valueOf(c).compareTo(d) + " " + Character.valueOf(c).equals(d) + " " + Character.valueOf(c).equals((Object) "x")); break;
            case 8: rs(n + " boxes", () -> Character.valueOf(c).toString() + Character.toString(c) + Character.valueOf(c).charValue() + Character.valueOf(c).hashCode()); break;
            case 9: r(n + " digit(" + radix + ")", () -> Character.digit(c, radix)); break;
            default: {
                char e = (char) rng.between(0x20, 0x24f);
                r("'" + esc(String.valueOf(e)) + "' all", () -> Character.isLetter(e) + " " + Character.isUpperCase(e) + " " + (int) Character.toUpperCase(e) + " " + (int) Character.toLowerCase(e) + " " + Character.getType(e) + " " + Character.isWhitespace(e) + " " + Character.getNumericValue(e));
            }
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int i = 0; i < 6; i++) {
            strs[i] = newStr();
        }
        for (int i = 0; i < 3; i++) {
            sbs[i] = new StringBuilder(newStr());
        }
        for (int i = 0; i < 2; i++) {
            sbfs[i] = new StringBuffer(newStr());
        }
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 50) {
                opString();
            } else if (k < 80) {
                opBuilder();
            } else {
                opChar();
            }
        }
        Out.flush();
    }
}
