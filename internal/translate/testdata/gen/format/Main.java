package gen.format;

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
 * Formatter: format strings drawn from the grammar
 * %[argument_index$][flags][width][.precision]conversion (and the
 * relative index <), with duplicated and illegal flags, unknown and
 * illegal conversions, every conversion and date suffix, over arguments
 * of every type, through String.format, String.formatted and printf.
 * Each operation prints the format, the arguments and the result or the
 * exception's class and message.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static final String CONVERSIONS = "bBhHsScCdoxXeEfgGaA%n";
    static final String DATE_SUFFIXES = "HIklMSLNpzZsQBbhAaCYyjmdeRTrDFc";
    static final String FLAGS = "-#+ 0,(";
    static final String BAD = "qwvyiKJ";

    static class Thing {
        final int n;

        Thing(int n) {
            this.n = n;
        }

        @Override
        public String toString() {
            return "Thing" + n;
        }

        @Override
        public int hashCode() {
            return n * 31;
        }
    }

    /** A Formattable that shows what formatTo received. */
    static class Shown implements Formattable {
        final String name;

        Shown(String name) {
            this.name = name;
        }

        @Override
        public void formatTo(Formatter fmt, int flags, int width, int precision) {
            fmt.format("<%s f=%d w=%d p=%d>", name, flags, width, precision);
        }

        @Override
        public String toString() {
            return "Shown(" + name + ")";
        }
    }

    /** An argument of a type the conversion accepts. */
    static Object argFor(char conv) {
        for (;;) {
            Object a = arg();
            if (a == null || rng.chance(3)) {
                return a;
            }
            switch (Character.toLowerCase(conv)) {
                case 'd': case 'o': case 'x':
                    if (a instanceof Byte || a instanceof Short || a instanceof Integer || a instanceof Long || a instanceof BigInteger) {
                        return a;
                    }
                    break;
                case 'e': case 'f': case 'g':
                    if (a instanceof Float || a instanceof Double || a instanceof BigDecimal) {
                        return a;
                    }
                    break;
                case 'a':
                    if (a instanceof Float || a instanceof Double) {
                        return a;
                    }
                    break;
                case 'c':
                    if (a instanceof Character || a instanceof Byte || a instanceof Short || a instanceof Integer) {
                        return a;
                    }
                    break;
                case 't':
                    if (a instanceof Long || a instanceof LocalDate || a instanceof LocalDateTime || a instanceof LocalTime || a instanceof OffsetDateTime || a instanceof ZonedDateTime || a instanceof Instant) {
                        return a;
                    }
                    break;
                default:
                    return a;
            }
        }
    }

    static String legalFlags(char conv, Object a) {
        switch (Character.toLowerCase(conv)) {
            case 'd': return "-+ 0,(";
            case 'o': case 'x': return a instanceof BigInteger ? "-#0+ (" : "-#0";
            case 'e': return "-#+ 0(";
            case 'f': return "-#+ 0,(";
            case 'g': return "-+ 0,(";
            case 'a': return "-#+ 0";
            default: return "-";
        }
    }

    /** A specifier the conversion mostly accepts, and its argument. */
    static String legalSpec(Object[] holder) {
        String convs = "sSbBhHcCdoxXeEfgGaAt%";
        char conv = convs.charAt(rng.nextInt(convs.length()));
        Object a = conv == '%' ? null : argFor(conv);
        holder[0] = a;
        StringBuilder b = new StringBuilder("%");
        String legal = legalFlags(conv, a);
        StringBuilder flags = new StringBuilder();
        int nf = rng.nextInt(3);
        for (int i = 0; i < nf; i++) {
            char f = legal.charAt(rng.nextInt(legal.length()));
            if (flags.indexOf(String.valueOf(f)) >= 0
                    || (f == '+' && flags.indexOf(" ") >= 0) || (f == ' ' && flags.indexOf("+") >= 0)
                    || (f == '-' && flags.indexOf("0") >= 0) || (f == '0' && flags.indexOf("-") >= 0)) {
                continue;
            }
            flags.append(f);
        }
        if (rng.chance(5)) {
            flags.append(FLAGS.charAt(rng.nextInt(FLAGS.length())));
        }
        b.append(flags);
        boolean needWidth = flags.indexOf("-") >= 0 || flags.indexOf("0") >= 0;
        if (needWidth ? rng.chance(97) : rng.chance(40)) {
            b.append(rng.between(1, 25));
        }
        boolean precOk = "sSbBhHeEfgGaA".indexOf(conv) >= 0;
        if (precOk ? rng.chance(50) : rng.chance(3)) {
            b.append('.').append(rng.between(0, 18));
        }
        if (conv == 't') {
            b.append(rng.chance(80) ? 't' : 'T').append(DATE_SUFFIXES.charAt(rng.nextInt(DATE_SUFFIXES.length())));
        } else {
            b.append(conv);
        }
        return b.toString();
    }

    static void opLegal() {
        StringBuilder f = new StringBuilder();
        java.util.List<Object> args = new java.util.ArrayList<>();
        int n = rng.between(1, 3);
        Object[] holder = new Object[1];
        for (int i = 0; i < n; i++) {
            if (rng.chance(30)) {
                f.append("|");
            }
            String sp = legalSpec(holder);
            f.append(sp);
            if (!sp.endsWith("%")) {
                args.add(holder[0]);
            }
        }
        if (rng.chance(5)) {
            args.add(arg());
        }
        run(f.toString(), args.toArray());
    }

    static void opFormattable() {
        if (rng.chance(20)) {
            Formattable fa = new Shown("d" + rng.nextInt(9));
            int flags = rng.nextInt(8);
            int width = rng.between(-1, 9);
            int precision = rng.between(-1, 9);
            Out.op("formatTo(new Formatter(), " + flags + ", " + width + ", " + precision + ")");
            Formatter fm = new Formatter();
            fa.formatTo(fm, flags, width, precision);
            Out.val("[" + fm + "]");
            return;
        }
        String fl = "";
        String[] choices = {"", "-", "#", "-#", "<"};
        fl = choices[rng.nextInt(choices.length)];
        StringBuilder sp = new StringBuilder("%").append(fl.equals("<") ? "" : fl);
        if (fl.contains("-") || rng.chance(40)) {
            sp.append(rng.between(1, 30));
        }
        if (rng.chance(40)) {
            sp.append('.').append(rng.between(0, 9));
        }
        sp.append(rng.chance(50) ? 's' : 'S');
        String fmt = sp.toString();
        if (fl.equals("<")) {
            fmt = "%s/" + fmt.replace("%", "%<");
        }
        run(fmt, new Object[] {new Shown("n" + rng.nextInt(9))});
    }

    static void opFormatter() {
        Formatter fm = new Formatter();
        int n = rng.between(1, 3);
        StringBuilder d = new StringBuilder("new Formatter()");
        try {
            for (int i = 0; i < n; i++) {
                Object[] holder = new Object[1];
                String sp = legalSpec(holder);
                d.append(".format(\"").append(sp).append("\", ").append(describe(holder[0])).append(")");
                if (i == 0) {
                    Out.op(d + "...");
                }
                fm = fm.format(sp, holder[0]);
            }
            Out.val("[" + fm.toString() + "] after " + d);
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static void run(String fmt, Object[] args) {
        StringBuilder d = new StringBuilder();
        for (int i = 0; i < args.length; i++) {
            d.append(i == 0 ? "" : ", ").append(describe(args[i]));
        }
        int how = rng.nextInt(10);
        Out.op((how < 7 ? "String.format" : how < 9 ? "formatted" : "printf") + "(\"" + fmt + "\", " + d + ")");
        try {
            String r;
            if (how < 7) {
                r = String.format(fmt, args);
            } else if (how < 9) {
                r = fmt.formatted(args);
            } else {
                System.out.printf(fmt, args);
                System.out.println();
                r = "(printed)";
            }
            Out.val("[" + r + "]");
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static Object arg() {
        int k = rng.nextInt(30);
        switch (k) {
            case 0: return Integer.valueOf(rng.between(-300, 300));
            case 1: return Integer.valueOf(rng.chance(50) ? Integer.MIN_VALUE : Integer.MAX_VALUE);
            case 2: return Long.valueOf(rng.nextLong() >> rng.nextInt(60));
            case 3: return Long.valueOf(rng.chance(50) ? Long.MIN_VALUE : Long.MAX_VALUE);
            case 4: return Short.valueOf((short) rng.between(-40000, 40000));
            case 5: return Byte.valueOf((byte) rng.between(-200, 200));
            case 6: return Character.valueOf("aZ0 é€\t".charAt(rng.nextInt(7)));
            case 7: {
                int[] cps = {0x41, 0x1F600, -1, 0x10FFFF, 0x110000, Integer.MAX_VALUE, 0xD800, 0};
                return Integer.valueOf(cps[rng.nextInt(cps.length)]);
            }
            case 8: {
                double[] ds = {0.0, -0.0, 1.0, -1.5, 0.1, 2.5, 1e-5, 123456.789, 1e20, -1e-300, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, Double.MIN_VALUE, Double.MAX_VALUE, 0.125, 1.0 / 3, 9.995, 0.5, 1e7, 12345678.9};
                return Double.valueOf(ds[rng.nextInt(ds.length)]);
            }
            case 9: return Double.valueOf((rng.nextDouble() - 0.5) * Math.pow(10, rng.between(-8, 12)));
            case 10: {
                float[] fs = {0f, -0f, 1.5f, 0.1f, 3.4e38f, 1e-40f, Float.NaN, Float.POSITIVE_INFINITY, 16777217f, 0.3f};
                return Float.valueOf(fs[rng.nextInt(fs.length)]);
            }
            case 11: return new BigInteger(Long.toString(rng.nextLong()) + (rng.chance(50) ? "123456789012" : ""));
            case 12: return BigInteger.valueOf(rng.between(-300, 300));
            case 13: {
                String[] bs = {"0", "0.00", "-1.50", "123.456", "1E+10", "0.000001234", "-99.995", "1234567.891", "5E-7", "100"};
                return new BigDecimal(bs[rng.nextInt(bs.length)]);
            }
            case 14: return new BigDecimal(BigInteger.valueOf(rng.between(-100000, 100000)), rng.between(-3, 6));
            case 15:
            case 16: {
                String[] ss = {"", "abc", "Hello, World", "ÄÖÜ", "x", "a%sb", "日本", "😀😀", "MiXeD"};
                return ss[rng.nextInt(ss.length)];
            }
            case 17: return null;
            case 18: return Boolean.valueOf(rng.chance(50));
            case 19: return new Thing(rng.between(-5, 50));
            case 20: return LocalDate.of(rng.between(-50, 3000), rng.between(1, 12), rng.between(1, 28));
            case 21: return LocalDateTime.of(rng.between(1, 2500), rng.between(1, 12), rng.between(1, 28), rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.between(0, 999_999_999));
            case 22: return LocalTime.of(rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.between(0, 999_999_999));
            case 23: return OffsetDateTime.of(rng.between(1900, 2100), rng.between(1, 12), rng.between(1, 28), rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), rng.between(0, 999_999_999), ZoneOffset.ofHoursMinutes(rng.between(-12, 14), 0));
            case 24: return ZonedDateTime.of(rng.between(1900, 2100), rng.between(1, 12), rng.between(1, 28), rng.between(0, 23), rng.between(0, 59), rng.between(0, 59), 0, ZoneOffset.ofHours(rng.between(-11, 11)));
            case 25: return Instant.ofEpochSecond(rng.nextLong() >> 34, rng.between(0, 999_999_999));
            case 26: return Long.valueOf(rng.nextLong() >> rng.between(20, 40));
            case 27: return Integer.valueOf(rng.between(-5, 5));
            case 28: return Double.valueOf(rng.between(-5, 5) / 4.0);
            default: return Character.valueOf((char) rng.between(0x20, 0x7e));
        }
    }

    static String describe(Object a) {
        if (a == null) {
            return "null";
        }
        String n = a.getClass().getSimpleName();
        return n + ":" + a;
    }

    static String spec() {
        StringBuilder b = new StringBuilder("%");
        int ix = rng.nextInt(10);
        if (ix < 2) {
            b.append(rng.between(0, 5)).append('$');
        } else if (ix == 2) {
            b.append('<');
        }
        int nf = rng.chance(50) ? 0 : rng.between(1, 3);
        for (int i = 0; i < nf; i++) {
            b.append(FLAGS.charAt(rng.nextInt(FLAGS.length())));
        }
        if (rng.chance(40)) {
            b.append(rng.between(1, 14));
        }
        if (rng.chance(35)) {
            b.append('.').append(rng.between(0, 9));
        }
        int c = rng.nextInt(100);
        if (c < 80) {
            b.append(CONVERSIONS.charAt(rng.nextInt(CONVERSIONS.length())));
        } else if (c < 95) {
            b.append(rng.chance(50) ? 't' : 'T');
            if (rng.chance(95)) {
                b.append(DATE_SUFFIXES.charAt(rng.nextInt(DATE_SUFFIXES.length())));
            }
        } else {
            b.append(BAD.charAt(rng.nextInt(BAD.length())));
        }
        return b.toString();
    }

    static void opFormat() {
        StringBuilder f = new StringBuilder();
        int n = rng.between(1, 3);
        for (int i = 0; i < n; i++) {
            if (rng.chance(40)) {
                f.append("[").append((char) ('a' + i)).append("]");
            }
            f.append(spec());
        }
        if (rng.chance(3)) {
            f.append('%');
        }
        String fmt = f.toString();
        int na = rng.nextInt(5);
        Object[] args = new Object[na];
        for (int i = 0; i < na; i++) {
            args[i] = arg();
        }
        run(fmt, args);
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 65) {
                opLegal();
            } else if (k < 90) {
                opFormat();
            } else if (k < 96) {
                opFormattable();
            } else {
                opFormatter();
            }
        }
        Out.flush();
    }
}
