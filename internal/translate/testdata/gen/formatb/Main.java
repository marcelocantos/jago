package gen.formatb;

import gen.common.Out;
import gen.common.Rng;
import java.math.BigDecimal;
import java.math.BigInteger;
import java.time.Instant;
import java.time.LocalDate;
import java.time.LocalDateTime;
import java.time.LocalTime;
import java.time.OffsetDateTime;
import java.time.ZoneOffset;
import java.time.ZonedDateTime;
import java.util.Formattable;
import java.util.Formatter;

/**
 * The second Formatter generator: what the first reaches thinly. Dense
 * floating-point values (random bit patterns, powers of ten and their
 * neighbours, decimal ties, subnormals, floats) over e f g a with every
 * flag, width and precision; BigDecimal and BigInteger; integers of every
 * width; strings with surrogates and special case mappings; dates and times
 * over every suffix and type, including the calendar's edges; malformed
 * specifiers; argument indices; Formattable through the Formatter.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static final String SUFFIXES = "HIklMSLNpzZsQBbhAaCYyjmdeRTrDFc";
    static final String ALPHABET = "%$<-#+ 0,(^.123456789tTsSdxXoeEfgGaAcCbBhHn%[]|qéz";

    static String describe(Object a) {
        if (a == null) {
            return "null";
        }
        return a.getClass().getSimpleName() + ":" + a;
    }

    static void run(String fmt, Object... args) {
        StringBuilder d = new StringBuilder();
        for (int i = 0; i < args.length; i++) {
            d.append(i == 0 ? "" : ", ").append(describe(args[i]));
        }
        Out.op("String.format(\"" + fmt + "\", " + d + ")");
        try {
            Out.val("[" + String.format(fmt, args) + "]");
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static String pick(String s) {
        return String.valueOf(s.charAt(rng.nextInt(s.length())));
    }

    /** Some flags from legal, possibly conflicting ones. */
    static String flags(String legal) {
        StringBuilder b = new StringBuilder();
        int n = rng.nextInt(4);
        for (int i = 0; i < n; i++) {
            String f = pick(legal);
            if (b.indexOf(f) >= 0) {
                continue;
            }
            if (rng.chance(85) && ((f.equals("+") && b.indexOf(" ") >= 0) || (f.equals(" ") && b.indexOf("+") >= 0)
                    || (f.equals("-") && b.indexOf("0") >= 0) || (f.equals("0") && b.indexOf("-") >= 0))) {
                continue;
            }
            b.append(f);
        }
        return b.toString();
    }

    static String width(String flags) {
        boolean need = flags.indexOf('-') >= 0 || flags.indexOf('0') >= 0;
        if (need ? rng.chance(96) : rng.chance(45)) {
            return String.valueOf(rng.chance(80) ? rng.between(1, 30) : rng.between(1, 60));
        }
        return "";
    }

    // Doubles.

    static double dbl() {
        int k = rng.nextInt(14);
        switch (k) {
            case 0:
                return Double.longBitsToDouble(rng.nextLong());
            case 1:
                return Double.longBitsToDouble(rng.nextLong() & 0x000fffffffffffffL);
            case 2:
                return Double.longBitsToDouble(rng.nextLong() & 0x7fffffffffffffffL);
            case 3: {
                double m = rng.nextDouble() * 10;
                return m * Math.pow(10, rng.between(-320, 308));
            }
            case 4: {
                double p = Math.pow(10, rng.between(-310, 308));
                long bits = Double.doubleToRawLongBits(p) + rng.between(-3, 3);
                return Double.longBitsToDouble(bits);
            }
            case 5: {
                // A decimal ending in 5, a tie at some precision.
                StringBuilder s = new StringBuilder();
                int digits = rng.between(0, 8);
                s.append(rng.between(1, 9));
                for (int i = 0; i < digits; i++) {
                    s.append(rng.between(0, 9));
                }
                s.append('5');
                return Double.parseDouble(s + "e" + rng.between(-12, 12));
            }
            case 6:
                return rng.between(-1000, 1000) / (double) (1 << rng.between(0, 12));
            case 7:
                return (double) rng.nextLong() / Math.pow(10, rng.between(0, 18));
            case 8:
                return Double.longBitsToDouble(rng.between(1, 40) * 1L << rng.between(0, 40));
            case 9: {
                double[] ds = {0.0, -0.0, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Double.MIN_VALUE, Double.MAX_VALUE, Double.MIN_NORMAL, 1e23, 9.999999999999999e22, 1e22, 8.41e21, 2e-323, 5e-324, 1e-5, 9.5, 99.5, 0.5, 1.5, 2.5, 0.05, 0.95, 0.995, 9.995, 99999.5, 999999.5, 0.0001, 0.00009999995, 123456789.0, 1234567890123456789.0, 4.35, 2.675, 1.005, 0.125, 0.375};
                return ds[rng.nextInt(ds.length)];
            }
            case 10:
                return Double.longBitsToDouble(0x3ff0000000000000L + rng.between(-5, 5));
            case 11:
                return (rng.nextDouble() - 0.5) * Math.pow(10, rng.between(-10, 25));
            case 12:
                return Math.nextUp((double) rng.between(1, 100000) / 8);
            default:
                return rng.between(-100000, 100000) / 1000.0;
        }
    }

    static float flt() {
        int k = rng.nextInt(6);
        switch (k) {
            case 0:
                return Float.intBitsToFloat((int) rng.nextLong());
            case 1:
                return Float.intBitsToFloat((int) (rng.nextLong() & 0x7fffff));
            case 2:
                return (float) (rng.nextDouble() * Math.pow(10, rng.between(-30, 30)));
            case 3:
                return (float) rng.between(-1000, 1000) / 8;
            case 4:
                return Float.parseFloat(rng.between(0, 99999) + "." + rng.between(0, 99999));
            default: {
                float[] fs = {0.1f, 0.2f, 0.3f, 16777216f, 1.17549435E-38f, 1.4E-45f, 3.4028235E38f, 1e10f, 1e-10f, 123456.79f};
                return fs[rng.nextInt(fs.length)];
            }
        }
    }

    static void opFloat() {
        String conv = pick("eEfgGaAffeegg");
        char c = Character.toLowerCase(conv.charAt(0));
        String legal = c == 'e' ? "-#+ 0(" : c == 'g' ? "-+ 0,(" : c == 'a' ? "-#+ 0" : "-#+ 0,(";
        if (rng.chance(4)) {
            legal = "-#+ 0,(";
        }
        String fl = flags(legal);
        StringBuilder f = new StringBuilder("%").append(fl).append(width(fl));
        if (rng.chance(75)) {
            int p = rng.chance(85) ? rng.between(0, 20) : rng.between(21, 340);
            f.append('.').append(p);
        }
        f.append(conv);
        Object a = rng.chance(25) ? (Object) Float.valueOf(flt()) : (Object) Double.valueOf(dbl());
        if (rng.chance(2)) {
            a = null;
        }
        if (rng.chance(40)) {
            // Two values: the second through a relative or explicit index.
            f.append(rng.chance(50) ? "|%<" : "|%1$").append(f.substring(1, f.length()).replaceAll("^[^%]*", ""));
            run(f.toString(), a);
            return;
        }
        run(f.toString(), a);
    }

    // BigDecimal, BigInteger and the integers.

    static BigDecimal bigDecimal() {
        int k = rng.nextInt(8);
        if (k == 0) {
            return BigDecimal.ZERO;
        }
        if (k == 1) {
            return new BigDecimal(BigInteger.ZERO, rng.between(-6, 12));
        }
        StringBuilder s = new StringBuilder();
        if (rng.chance(40)) {
            s.append('-');
        }
        int digits = rng.chance(80) ? rng.between(1, 12) : rng.between(13, 45);
        s.append(rng.between(1, 9));
        for (int i = 1; i < digits; i++) {
            s.append(rng.chance(15) ? 9 : rng.chance(10) ? 5 : rng.between(0, 9));
        }
        return new BigDecimal(new BigInteger(s.toString()), rng.between(-8, 40));
    }

    static void opBigDecimal() {
        String conv = pick("eEfgGff");
        char c = Character.toLowerCase(conv.charAt(0));
        String fl = flags(c == 'e' ? "-#+ 0(" : c == 'g' ? "-+ 0,(" : "-#+ 0,(");
        StringBuilder f = new StringBuilder("%").append(fl).append(width(fl));
        if (rng.chance(75)) {
            f.append('.').append(rng.chance(85) ? rng.between(0, 20) : rng.between(21, 60));
        }
        f.append(conv);
        run(f.toString(), rng.chance(2) ? null : bigDecimal());
    }

    static Object integral() {
        int k = rng.nextInt(12);
        switch (k) {
            case 0: return Byte.valueOf((byte) rng.between(-128, 127));
            case 1: return Short.valueOf((short) rng.between(-32768, 32767));
            case 2: return Integer.valueOf(rng.between(-100000, 100000));
            case 3: return Integer.valueOf((int) rng.nextLong());
            case 4: return Long.valueOf(rng.nextLong() >> rng.nextInt(63));
            case 5: {
                long[] ls = {0L, -1L, 1L, Long.MIN_VALUE, Long.MAX_VALUE, 999L, 1000L, -1000L, 1234567L};
                return Long.valueOf(ls[rng.nextInt(ls.length)]);
            }
            case 6: {
                int[] is = {0, -1, 1, Integer.MIN_VALUE, Integer.MAX_VALUE, 999, 1000, -1000, 8, 7, 255, 256};
                return Integer.valueOf(is[rng.nextInt(is.length)]);
            }
            case 7: return Byte.valueOf((byte) rng.nextInt(256));
            case 8: return Short.valueOf((short) rng.nextInt(65536));
            case 9: {
                StringBuilder s = new StringBuilder(rng.chance(50) ? "-" : "");
                int digits = rng.between(1, 40);
                s.append(rng.between(1, 9));
                for (int i = 1; i < digits; i++) {
                    s.append(rng.between(0, 9));
                }
                return new BigInteger(s.toString());
            }
            case 10: return BigInteger.valueOf(rng.between(-1000, 1000));
            default: return BigInteger.ZERO;
        }
    }

    static void opInteger() {
        String conv = pick("dddoxxXdoX");
        Object a = integral();
        String legal = "d".equals(conv) ? "-+ 0,(" : (a instanceof BigInteger ? "-#0+ (" : "-#0");
        if (rng.chance(5)) {
            legal = "-#+ 0,(";
        }
        String fl = flags(legal);
        StringBuilder f = new StringBuilder("%").append(fl).append(width(fl));
        if (rng.chance(3)) {
            f.append('.').append(rng.between(0, 5));
        }
        f.append(conv);
        run(f.toString(), rng.chance(2) ? null : a);
    }

    // Characters and strings.

    static String text() {
        String[] ts = {"", "a", "abc", "Hello, World", "ß", "ßß", "ŉ", "ǰ", "ﬃ", "İ", "ΐ", "Ǆ", "ǅ", "ÄÖÜ", "日本語", "😀", "a😀b", "😀😀😀", String.valueOf((char) 0xd83d), String.valueOf((char) 0xde00) + "x", "x" + String.valueOf((char) 0xd83d), "MiXeD cAsE", "tab\there", "%s", "null", "ǈ", "ᾳ", "ΐβ"};
        return ts[rng.nextInt(ts.length)];
    }

    static void opText() {
        String conv = pick("sSbBhHcCsSsS");
        String fl = flags(conv.equalsIgnoreCase("s") ? "-#" : "-");
        StringBuilder f = new StringBuilder("%").append(fl).append(width(fl));
        if (!conv.equalsIgnoreCase("c") && rng.chance(50)) {
            f.append('.').append(rng.between(0, 6));
        }
        f.append(conv);
        Object a;
        if (conv.equalsIgnoreCase("c")) {
            int k = rng.nextInt(6);
            if (k == 0) {
                a = Character.valueOf((char) rng.between(0, 0x2000));
            } else if (k == 1) {
                a = Integer.valueOf(rng.chance(50) ? rng.between(0, 0x10ffff) : (int) rng.nextLong());
            } else if (k == 2) {
                a = Short.valueOf((short) rng.between(-100, 3000));
            } else if (k == 3) {
                a = Byte.valueOf((byte) rng.between(-128, 127));
            } else if (k == 4) {
                a = Character.valueOf("ßŉǰﬃİ😀".charAt(rng.nextInt(7)));
            } else {
                a = rng.chance(50) ? null : (Object) Long.valueOf(65);
            }
        } else {
            int k = rng.nextInt(5);
            a = k == 0 ? null : k == 1 ? (Object) Boolean.valueOf(rng.chance(50)) : k == 2 ? (Object) Integer.valueOf(rng.between(-100, 100)) : (Object) text();
        }
        run(f.toString(), a);
    }

    // Dates and times.

    static Object temporal() {
        int k = rng.nextInt(12);
        switch (k) {
            case 0: return Long.valueOf(rng.nextLong() >> rng.nextInt(60));
            case 1: return Long.valueOf(rng.nextLong() >> rng.between(20, 45));
            case 2: {
                long[] ls = {0L, -1L, 1L, Long.MIN_VALUE, Long.MAX_VALUE, -12219292800000L, -12219292800001L, -12219379200000L, -62135769600000L, -62135769600001L, -62198755200000L, 951782400000L, 4107542400000L, -86400000L};
                return Long.valueOf(ls[rng.nextInt(ls.length)]);
            }
            case 3: return LocalDate.of(rng.between(-4712, 9999), rng.between(1, 12), rng.between(1, 28));
            case 4: return LocalDate.of(rng.chance(50) ? rng.between(1580, 1584) : rng.between(-99999, 99999), rng.between(1, 12), rng.between(1, 28));
            case 5: return LocalTime.of(rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.chance(30) ? 0 : rng.between(0, 999999999));
            case 6: return LocalDateTime.of(rng.between(1, 2500), rng.between(1, 12), rng.between(1, 28), rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.between(0, 999999999));
            case 7: return OffsetDateTime.of(rng.between(1, 2500), rng.between(1, 12), rng.between(1, 28), rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.between(0, 999999999), ZoneOffset.ofTotalSeconds(rng.between(-18 * 3600, 18 * 3600)));
            case 8: return ZonedDateTime.of(rng.between(-999, 3000), rng.between(1, 12), rng.between(1, 28), rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.between(0, 999999999), ZoneOffset.ofTotalSeconds(rng.chance(50) ? rng.between(-12, 14) * 3600 : rng.between(-12 * 3600, 14 * 3600)));
            case 9: return Instant.ofEpochSecond(rng.nextLong() >> rng.between(20, 62), rng.between(0, 999999999));
            case 10: return Instant.ofEpochSecond(rng.between(-100000, 100000), rng.chance(30) ? 0 : rng.between(0, 999999999));
            default: return rng.chance(50) ? OffsetDateTime.of(2020, 2, 29, 23, 59, 59, 999999999, ZoneOffset.UTC) : ZonedDateTime.of(2020, 3, 1, 0, 0, 0, 0, ZoneOffset.UTC);
        }
    }

    static void opTime() {
        StringBuilder f = new StringBuilder();
        int n = rng.between(1, 4);
        for (int i = 0; i < n; i++) {
            if (i > 0) {
                f.append(rng.chance(50) ? "|" : " ");
            }
            f.append('%');
            if (i > 0 && rng.chance(60)) {
                f.append('<');
            }
            if (rng.chance(20)) {
                f.append('-');
                f.append(rng.between(1, 30));
            } else if (rng.chance(10)) {
                f.append(rng.between(1, 30));
            }
            f.append(rng.chance(80) ? 't' : 'T').append(pick(rng.chance(3) ? "qxXvW%" : SUFFIXES));
        }
        run(f.toString(), temporal(), temporal());
    }

    // Malformed and index-heavy specifiers.

    static Object plain() {
        int k = rng.nextInt(10);
        switch (k) {
            case 0: return Integer.valueOf(rng.between(-5, 300));
            case 1: return Double.valueOf(rng.between(-50, 50) / 4.0);
            case 2: return text();
            case 3: return null;
            case 4: return Long.valueOf(rng.nextLong() >> 20);
            case 5: return BigDecimal.valueOf(rng.between(-1000, 1000), rng.between(0, 5));
            case 6: return Character.valueOf((char) rng.between(0x41, 0x7a));
            case 7: return Boolean.valueOf(rng.chance(50));
            case 8: return LocalDate.of(2020, rng.between(1, 12), rng.between(1, 28));
            default: return BigInteger.valueOf(rng.between(-100, 100));
        }
    }

    static void opMalformed() {
        StringBuilder f = new StringBuilder();
        int n = rng.between(1, 3);
        for (int i = 0; i < n; i++) {
            if (rng.chance(30)) {
                f.append("ab ");
            }
            f.append('%');
            int len = rng.between(0, 7);
            for (int j = 0; j < len; j++) {
                if (rng.chance(8)) {
                    f.append(rng.chance(50) ? "99999999999" : rng.chance(50) ? "2147483647" : "2147483648");
                } else {
                    f.append(ALPHABET.charAt(rng.nextInt(ALPHABET.length())));
                }
            }
            if (rng.chance(70)) {
                f.append(pick("sdxeEfgaAbBhHcCoStT"));
                if (rng.chance(30)) {
                    f.append(pick(SUFFIXES));
                }
            }
        }
        int na = rng.nextInt(4);
        Object[] args = new Object[na];
        for (int i = 0; i < na; i++) {
            args[i] = plain();
        }
        run(f.toString(), args);
    }

    static void opIndex() {
        StringBuilder f = new StringBuilder();
        int n = rng.between(2, 6);
        for (int i = 0; i < n; i++) {
            if (i > 0) {
                f.append(' ');
            }
            f.append('%');
            int k = rng.nextInt(5);
            if (k == 0) {
                f.append(rng.between(1, 4)).append('$');
            } else if (k == 1) {
                f.append('<');
            } else if (k == 2) {
                f.append(rng.between(0, 5)).append('$');
            }
            f.append(pick(rng.chance(15) ? "n%" : "sdsxsfs"));
        }
        int na = rng.nextInt(5);
        Object[] args = new Object[na];
        for (int i = 0; i < na; i++) {
            args[i] = rng.chance(50) ? (Object) Integer.valueOf(rng.between(1, 99)) : (Object) text();
        }
        run(f.toString(), args);
    }

    // Formattable and Formatter.

    static class Shown implements Formattable {
        final String name;
        final int mode;

        Shown(String name, int mode) {
            this.name = name;
            this.mode = mode;
        }

        @Override
        public void formatTo(Formatter fmt, int flags, int width, int precision) {
            if (mode == 1) {
                fmt.format("<%s", name);
                fmt.format("%5d|", Integer.valueOf(flags));
                fmt.format(">");
            } else if (mode == 2) {
                fmt.format("[%-6s%s]", name, "x");
            } else {
                fmt.format("<%s f=%d w=%d p=%d>", name, flags, width, precision);
            }
        }

        @Override
        public String toString() {
            return "Shown(" + name + ")";
        }
    }

    static void opFormattable() {
        String fl = flags("-#");
        StringBuilder f = new StringBuilder("%").append(rng.chance(15) ? "<" : "").append(fl).append(width(fl));
        if (rng.chance(40)) {
            f.append('.').append(rng.between(0, 9));
        }
        f.append(rng.chance(50) ? 's' : 'S');
        String fmt = "%s " + f + " %s " + f.toString().replace("<", "");
        run(fmt, new Shown("a" + rng.nextInt(9), rng.nextInt(3)), new Shown("b", rng.nextInt(3)), "tail");
    }

    static void opFormatter() {
        Formatter fm = new Formatter();
        int n = rng.between(1, 4);
        StringBuilder d = new StringBuilder("new Formatter()");
        Out.op("Formatter x" + n);
        try {
            for (int i = 0; i < n; i++) {
                String sp = "%" + (rng.chance(50) ? "-" + rng.between(1, 8) : "") + pick("sdxfSb");
                Object a = rng.chance(70) ? (Object) Integer.valueOf(rng.between(0, 99)) : (Object) text();
                d.append(".format(\"").append(sp).append("\", ").append(describe(a)).append(")");
                fm.format(sp, a);
                Out.val("[" + fm.toString() + "]");
            }
        } catch (Throwable t) {
            Out.ex(t);
            Out.val("[" + fm.toString() + "] after " + d);
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 24) {
                opFloat();
            } else if (k < 34) {
                opBigDecimal();
            } else if (k < 50) {
                opInteger();
            } else if (k < 60) {
                opText();
            } else if (k < 76) {
                opTime();
            } else if (k < 88) {
                opMalformed();
            } else if (k < 92) {
                opIndex();
            } else if (k < 96) {
                opFormattable();
            } else {
                opFormatter();
            }
        }
        Out.flush();
    }
}
