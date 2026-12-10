package gen.numbers;

import gen.common.Out;
import gen.common.Rng;
import java.util.function.Supplier;

/**
 * Math, StrictMath and the boxes: Integer, Long, Short, Byte, Double,
 * Float, Boolean and Number. Bit operations, unsigned arithmetic,
 * exact arithmetic and its overflows, floor and ceiling division,
 * rounding, the floating-point functions over ordinary and special
 * values (signed zeros, NaN, infinities, subnormals, the limits),
 * parsing in every radix with malformed text, and printing.
 * Floating-point results print as their bits as well as their text.
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;

    static void r(String what, Supplier<Object> s) {
        Out.op(what);
        try {
            Out.val(s.get());
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    static String d(double x) {
        return x + "/" + Long.toHexString(Double.doubleToRawLongBits(x));
    }

    static String f(float x) {
        return x + "/" + Integer.toHexString(Float.floatToIntBits(x));
    }

    /**
     * Math's sin, cos and tan are HotSpot intrinsics that may differ from
     * StrictMath (fdlibm) by one ulp, and give a different NaN for NaN and
     * infinite arguments (the named difference, r2_math_sin_cos): what is
     * printed is StrictMath's exact value and whether Math is within one
     * ulp of it.
     */
    static String near(double m, double s) {
        if (Double.isNaN(m) && Double.isNaN(s)) {
            return "NaN";
        }
        if (Math.abs(m - s) <= Math.ulp(s)) {
            return "~" + d(s);
        }
        return d(m) + "!=" + d(s);
    }

    static int i() {
        int k = rng.nextInt(100);
        if (k < 40) {
            return rng.between(-300, 300);
        }
        if (k < 70) {
            return (int) rng.nextLong();
        }
        int[] edge = {Integer.MIN_VALUE, Integer.MAX_VALUE, 0, 1, -1, Integer.MIN_VALUE + 1, Integer.MAX_VALUE - 1, 1 << 30, -(1 << 30), 65536, 255, -128};
        return edge[rng.nextInt(edge.length)];
    }

    static long l() {
        int k = rng.nextInt(100);
        if (k < 30) {
            return rng.between(-300, 300);
        }
        if (k < 70) {
            return rng.nextLong() >> rng.nextInt(64);
        }
        long[] edge = {Long.MIN_VALUE, Long.MAX_VALUE, 0, 1, -1, Long.MIN_VALUE + 1, Long.MAX_VALUE - 1, Integer.MAX_VALUE, Integer.MIN_VALUE, 1L << 62, 4294967296L, 4294967295L};
        return edge[rng.nextInt(edge.length)];
    }

    static double dv() {
        int k = rng.nextInt(100);
        if (k < 30) {
            return (rng.nextDouble() - 0.5) * Math.pow(10, rng.between(-10, 10));
        }
        if (k < 45) {
            return Double.longBitsToDouble(rng.nextLong());
        }
        if (k < 60) {
            return rng.between(-50, 50) / 4.0;
        }
        double[] edge = {0.0, -0.0, 1.0, -1.0, 0.5, -0.5, 1.5, 2.5, -2.5, Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY,
            Double.MIN_VALUE, -Double.MIN_VALUE, Double.MIN_NORMAL, Double.MAX_VALUE, -Double.MAX_VALUE, Math.PI, Math.E, Math.PI / 2, Math.PI / 4,
            1e300, 1e-300, 1e16, 9007199254740993.0, 0.1, 1e308, 709.782712893384, -745.1332191019411, 1e22, 1e23, 4.9e-324, 2.2250738585072014E-308,
            0.49999999999999994, 4503599627370497.0, -4503599627370497.5, 1.0e-5, 0.001, 123456789.0, 2147483647.5, -2147483648.5, 9.223372036854776E18};
        return edge[rng.nextInt(edge.length)];
    }

    static float fv() {
        int k = rng.nextInt(100);
        if (k < 40) {
            return (float) dv();
        }
        if (k < 60) {
            return Float.intBitsToFloat((int) rng.nextLong());
        }
        float[] edge = {0f, -0f, 1f, -1f, 0.5f, 2.5f, Float.NaN, Float.POSITIVE_INFINITY, Float.NEGATIVE_INFINITY, Float.MIN_VALUE, Float.MAX_VALUE,
            Float.MIN_NORMAL, 0.1f, 16777217f, 3.4028235e38f, 1.0e-45f, 8388608.5f};
        return edge[rng.nextInt(edge.length)];
    }

    static int radix() {
        return rng.chance(80) ? new int[] {2, 8, 10, 16, 36}[rng.nextInt(5)] : rng.between(-1, 40);
    }

    static String text() {
        int k = rng.nextInt(100);
        if (k < 30) {
            return Integer.toString(i());
        }
        if (k < 45) {
            return Long.toString(l());
        }
        if (k < 60) {
            return Double.toString(dv());
        }
        String[] s = {"", "-", "+", "+5", "-0", "007", " 1", "1 ", "1_000", "0x1F", "0X1f", "#ff", "-#7", "010", "08", "1e3", "1E-3", ".5", "5.", "1.5f", "1.5d", "NaN",
            "-Infinity", "Infinity", "infinity", "0x1.8p1", "0x.8P-2", "1e400", "1e-400", "2147483648", "-2147483649", "9223372036854775808", "-9223372036854775809",
            "4294967295", "4294967296", "18446744073709551615", "18446744073709551616", "true", "TRUE", "True", "yes", "١٢٣", "１２", "z", "Z9", "7fffffff",
            "-80000000", "ffffffff", "1.7976931348623157E309", "4.9E-325", "  2.5  ", "\t3\n", "0.1e1", "1__0", "0b101", "+-1"};
        return s[rng.nextInt(s.length)];
    }

    static void opInt() {
        int a = i(), b = i();
        int sh = rng.chance(70) ? rng.between(-5, 40) : i();
        switch (rng.nextInt(30)) {
            case 0: r("bits " + a, () -> Integer.bitCount(a) + " " + Integer.highestOneBit(a) + " " + Integer.lowestOneBit(a) + " " + Integer.numberOfLeadingZeros(a) + " " + Integer.numberOfTrailingZeros(a) + " " + Integer.reverse(a) + " " + Integer.reverseBytes(a) + " " + Integer.signum(a)); break;
            case 1: r("rotate " + a + " " + sh, () -> Integer.rotateLeft(a, sh) + " " + Integer.rotateRight(a, sh) + " " + (a << sh) + " " + (a >> sh) + " " + (a >>> sh)); break;
            case 2: r("unsigned " + a + " " + b, () -> Integer.compareUnsigned(a, b) + " " + Integer.toUnsignedLong(a) + " " + Integer.toUnsignedString(a)); break;
            case 3: r("divideUnsigned " + a + " " + b, () -> Integer.divideUnsigned(a, b) + " " + Integer.remainderUnsigned(a, b)); break;
            case 4: r("strings " + a, () -> Integer.toBinaryString(a) + " " + Integer.toHexString(a) + " " + Integer.toOctalString(a) + " " + Integer.toString(a)); break;
            case 5: {
                int rd = radix();
                r("Integer.toString(" + a + ", " + rd + ")", () -> Integer.toString(a, rd));
                break;
            }
            case 6: {
                String t = text();
                r("Integer.parseInt(\"" + t + "\")", () -> Integer.parseInt(t));
                break;
            }
            case 7: {
                String t = text();
                int rd = radix();
                r("Integer.parseInt(\"" + t + "\", " + rd + ")", () -> Integer.parseInt(t, rd));
                break;
            }
            case 8: {
                String t = text();
                r("Integer.valueOf/decode(\"" + t + "\")", () -> Integer.valueOf(t) + " " + Integer.decode(t));
                break;
            }
            case 9: {
                String t = text();
                r("Integer.decode(\"" + t + "\")", () -> Integer.decode(t));
                break;
            }
            case 10: {
                String t = text();
                r("Integer.parseUnsignedInt(\"" + t + "\")", () -> Integer.parseUnsignedInt(t));
                break;
            }
            case 11: r("compare/sum/max/min " + a + " " + b, () -> Integer.compare(a, b) + " " + Integer.sum(a, b) + " " + Integer.max(a, b) + " " + Integer.min(a, b) + " " + Integer.hashCode(a)); break;
            case 12: r("box " + a + " " + b, () -> {
                Integer x = Integer.valueOf(a);
                Integer y = new Integer(b);
                return x.compareTo(y) + " " + x.equals(y) + " " + x.equals((long) a) + " " + x.hashCode() + " " + x.toString() + " " + x.byteValue() + " " + x.shortValue() + " " + x.intValue() + " " + x.longValue() + " " + x.floatValue() + " " + x.doubleValue();
            }); break;
            case 13: r("exact " + a + " " + b, () -> Math.addExact(a, b)); break;
            case 14: r("subtractExact " + a + " " + b, () -> Math.subtractExact(a, b)); break;
            case 15: r("multiplyExact " + a + " " + b, () -> Math.multiplyExact(a, b)); break;
            case 16: r("negate/increment/decrement/absExact " + a, () -> Math.negateExact(a) + " " + Math.incrementExact(a) + " " + Math.decrementExact((long) a) + " " + Math.absExact(a) + " " + Math.decrementExact(a)); break;
            case 17: r("floorDiv/floorMod/ceilDiv " + a + " " + b, () -> Math.floorDiv(a, b) + " " + Math.floorMod(a, b) + " " + Math.ceilDiv(a, b)); break;
            case 18: r("abs/max/min " + a + " " + b, () -> Math.abs(a) + " " + Math.max(a, b) + " " + Math.min(a, b) + " " + StrictMath.abs(a) + " " + StrictMath.max(a, b) + " " + StrictMath.min(a, b)); break;
            case 19: {
                long v = l();
                int lo = Math.min(a, b), hi = Math.max(a, b);
                r("clamp(" + v + ", " + lo + ", " + hi + ")", () -> Math.clamp(v, lo, hi) + " " + Math.clamp(v, hi, lo));
                break;
            }
            case 20: {
                short s = (short) a;
                byte y = (byte) b;
                r("short/byte " + s + " " + y, () -> Short.compare(s, (short) b) + " " + Short.reverseBytes(s) + " " + Short.toUnsignedInt(s) + " " + Short.toUnsignedLong(s) + " " + Short.valueOf(s).hashCode() + " " + Short.valueOf(s).equals(s) + " " + Short.toString(s)
                    + " " + Byte.compare(y, (byte) a) + " " + Byte.toUnsignedInt(y) + " " + Byte.toUnsignedLong(y) + " " + Byte.valueOf(y).hashCode() + " " + Byte.valueOf(y).equals(y) + " " + Byte.toString(y));
                break;
            }
            case 21: {
                Short s = (short) a;
                Byte y = (byte) b;
                r("Short/Byte boxes " + s + " " + y, () -> s.shortValue() + " " + s.intValue() + " " + s.longValue() + " " + s.doubleValue() + " " + s.toString() + " " + y.byteValue() + " " + y.intValue() + " " + y.longValue() + " " + y.doubleValue() + " " + y.toString());
                break;
            }
            case 22: {
                String t = text();
                int rd = radix();
                r("Short.parseShort(\"" + t + "\") / Byte.parseByte", () -> {
                    String out = "";
                    try {
                        out += Short.parseShort(t) + " ";
                    } catch (NumberFormatException x) {
                        out += x + " ";
                    }
                    try {
                        out += Short.parseShort(t, rd) + " ";
                    } catch (NumberFormatException x) {
                        out += x + " ";
                    }
                    try {
                        out += Byte.parseByte(t) + " ";
                    } catch (NumberFormatException x) {
                        out += x + " ";
                    }
                    return out + Byte.parseByte(t, rd);
                });
                break;
            }
            case 23: {
                Number n = rng.chance(50) ? (Number) Integer.valueOf(a) : (rng.chance(50) ? (Number) Long.valueOf((long) a * b) : (Number) Double.valueOf(a / 3.0));
                r("Number " + n, () -> n.byteValue() + " " + n.shortValue() + " " + n.intValue() + " " + n.longValue() + " " + n.floatValue() + " " + n.doubleValue());
                break;
            }
            default: {
                boolean p = rng.chance(50), q = rng.chance(50);
                String t = text();
                r("Boolean " + p + " " + q + " \"" + t + "\"", () -> Boolean.compare(p, q) + " " + Boolean.valueOf(p).compareTo(q) + " " + Boolean.valueOf(p).equals(q) + " " + Boolean.hashCode(p) + " " + Boolean.valueOf(q).hashCode()
                    + " " + Boolean.logicalAnd(p, q) + " " + Boolean.logicalOr(p, q) + " " + Boolean.logicalXor(p, q) + " " + Boolean.parseBoolean(t) + " " + Boolean.valueOf(t) + " " + Boolean.toString(p)
                    + " " + Boolean.valueOf(p).toString() + " " + Boolean.valueOf(p).booleanValue() + " " + Boolean.TRUE + " " + Boolean.FALSE);
            }
        }
    }

    static void opLong() {
        long a = l(), b = l();
        int sh = rng.chance(70) ? rng.between(-5, 70) : i();
        switch (rng.nextInt(20)) {
            case 0: r("bits " + a, () -> Long.bitCount(a) + " " + Long.highestOneBit(a) + " " + Long.lowestOneBit(a) + " " + Long.numberOfLeadingZeros(a) + " " + Long.numberOfTrailingZeros(a) + " " + Long.reverse(a) + " " + Long.reverseBytes(a) + " " + Long.signum(a)); break;
            case 1: r("rotate " + a + " " + sh, () -> Long.rotateLeft(a, sh) + " " + Long.rotateRight(a, sh) + " " + (a << sh) + " " + (a >> sh) + " " + (a >>> sh)); break;
            case 2: r("unsigned " + a + " " + b, () -> Long.compareUnsigned(a, b) + " " + Long.toUnsignedString(a)); break;
            case 3: r("divideUnsigned " + a + " " + b, () -> Long.divideUnsigned(a, b) + " " + Long.remainderUnsigned(a, b)); break;
            case 4: r("strings " + a, () -> Long.toBinaryString(a) + " " + Long.toHexString(a) + " " + Long.toOctalString(a) + " " + Long.toString(a)); break;
            case 5: {
                int rd = radix();
                r("Long.toString(" + a + ", " + rd + ")", () -> Long.toString(a, rd));
                break;
            }
            case 6: {
                String t = text();
                r("Long.parseLong(\"" + t + "\")", () -> Long.parseLong(t));
                break;
            }
            case 7: {
                String t = text();
                int rd = radix();
                r("Long.parseLong(\"" + t + "\", " + rd + ")", () -> Long.parseLong(t, rd));
                break;
            }
            case 8: {
                String t = text();
                r("Long.valueOf/decode(\"" + t + "\")", () -> Long.valueOf(t) + " " + Long.decode(t));
                break;
            }
            case 9: {
                String t = text();
                r("Long.parseUnsignedLong(\"" + t + "\")", () -> Long.parseUnsignedLong(t));
                break;
            }
            case 10: r("compare/sum/max/min " + a + " " + b, () -> Long.compare(a, b) + " " + Long.sum(a, b) + " " + Long.max(a, b) + " " + Long.min(a, b) + " " + Long.hashCode(a)); break;
            case 11: r("box " + a + " " + b, () -> {
                Long x = Long.valueOf(a);
                Long y = new Long(b);
                return x.compareTo(y) + " " + x.equals(y) + " " + x.equals((int) a) + " " + x.hashCode() + " " + x.toString() + " " + x.intValue() + " " + x.longValue() + " " + x.floatValue() + " " + x.doubleValue();
            }); break;
            case 12: r("addExact/subtractExact " + a + " " + b, () -> Math.addExact(a, b) + " " + Math.subtractExact(a, b)); break;
            case 13: r("multiplyExact " + a + " " + b, () -> Math.multiplyExact(a, b) + " " + Math.multiplyExact(a, (int) b)); break;
            case 14: r("negate/increment/decrement/abs/toInt " + a, () -> Math.negateExact(a) + " " + Math.incrementExact(a) + " " + Math.decrementExact(a) + " " + Math.absExact(a) + " " + Math.abs(a) + " " + Math.toIntExact(a)); break;
            case 15: r("floorDiv/floorMod/ceilDiv " + a + " " + b, () -> Math.floorDiv(a, b) + " " + Math.floorMod(a, b) + " " + Math.floorDiv(a, (int) b) + " " + Math.floorMod(a, (int) b) + " " + Math.ceilDiv(a, b)); break;
            case 16: r("multiplyHigh " + a + " " + b, () -> Math.multiplyHigh(a, b) + " " + Math.max(a, b) + " " + Math.min(a, b)); break;
            case 17: {
                long lo = Math.min(a, b), hi = Math.max(a, b), v = l();
                r("clamp(" + v + ", " + lo + ", " + hi + ")", () -> Math.clamp(v, lo, hi) + " " + Math.clamp(v, hi, lo));
                break;
            }
            default: r("long box ops " + a, () -> Long.valueOf(a).hashCode() + " " + Long.valueOf(a).intValue());
        }
    }

    static void opDouble() {
        double x = dv(), y = dv(), z = dv();
        switch (rng.nextInt(26)) {
            case 0: r("Double.toString " + d(x), () -> Double.toString(x) + " " + Double.toHexString(x) + " " + String.valueOf(x)); break;
            case 1: {
                String t = text();
                r("Double.parseDouble(\"" + t + "\")", () -> d(Double.parseDouble(t)));
                break;
            }
            case 2: {
                String t = text();
                r("Double.valueOf(\"" + t + "\")", () -> d(Double.valueOf(t)));
                break;
            }
            case 3: r("bits " + d(x), () -> Double.doubleToLongBits(x) + " " + Double.doubleToRawLongBits(x) + " " + Double.isNaN(x) + " " + Double.isInfinite(x) + " " + Double.isFinite(x) + " " + Double.hashCode(x) + " " + d(Double.longBitsToDouble(Double.doubleToLongBits(x)))); break;
            case 4: r("compare " + d(x) + " " + d(y), () -> Double.compare(x, y) + " " + Double.valueOf(x).compareTo(y) + " " + Double.valueOf(x).equals(y) + " " + (x == y) + " " + (x < y) + " " + d(Double.max(x, y)) + " " + d(Double.min(x, y)) + " " + d(Double.sum(x, y))); break;
            case 5: r("box " + d(x), () -> {
                Double b = Double.valueOf(x);
                Double c = new Double(y);
                return b.hashCode() + " " + b.isNaN() + " " + b.isInfinite() + " " + b.intValue() + " " + b.longValue() + " " + f(b.floatValue()) + " " + d(b.doubleValue()) + " " + b + " " + c.toString();
            }); break;
            case 6: r("casts " + d(x), () -> (int) x + " " + (long) x + " " + f((float) x) + " " + (short) x + " " + (byte) x + " " + (char) x); break;
            case 7: r("round/rint/floor/ceil " + d(x), () -> Math.round(x) + " " + Math.round((float) x) + " " + d(Math.rint(x)) + " " + d(Math.floor(x)) + " " + d(Math.ceil(x)) + " " + d(StrictMath.floor(x)) + " " + d(StrictMath.ceil(x))); break;
            case 8: r("abs/signum/copySign/ulp " + d(x) + " " + d(y), () -> d(Math.abs(x)) + " " + d(Math.signum(x)) + " " + d(Math.copySign(x, y)) + " " + d(Math.ulp(x)) + " " + d(StrictMath.abs(x)) + " " + f(Math.abs((float) x)) + " " + f(Math.signum((float) x))); break;
            case 9: r("nextUp/nextDown/getExponent/scalb " + d(x), () -> {
                int sc = rng.between(-1100, 1100);
                return d(Math.nextUp(x)) + " " + d(Math.nextDown(x)) + " " + f(Math.nextUp((float) x)) + " " + f(Math.nextDown((float) x)) + " " + Math.getExponent(x) + " " + d(Math.scalb(x, sc)) + " " + sc;
            }); break;
            case 10: r("max/min " + d(x) + " " + d(y), () -> d(Math.max(x, y)) + " " + d(Math.min(x, y)) + " " + f(Math.max((float) x, (float) y)) + " " + f(Math.min((float) x, (float) y))); break;
            case 11: r("arith " + d(x) + " " + d(y), () -> d(x + y) + " " + d(x - y) + " " + d(x * y) + " " + d(x / y) + " " + d(x % y) + " " + d(Math.IEEEremainder(x, y))); break;
            case 12: r("fma " + d(x) + " " + d(y) + " " + d(z), () -> d(Math.fma(x, y, z))); break;
            case 13: r("hypot/atan2 " + d(x) + " " + d(y), () -> d(Math.hypot(x, y)) + " " + d(StrictMath.hypot(x, y)) + " " + d(StrictMath.atan2(x, y))); break;
            case 14: r("sqrt/cbrt " + d(x), () -> d(Math.sqrt(x)) + " " + d(StrictMath.sqrt(x)) + " " + d(Math.cbrt(x)) + " " + d(StrictMath.cbrt(x))); break;
            case 15: r("StrictMath trig " + d(x), () -> d(StrictMath.sin(x)) + " " + d(StrictMath.cos(x)) + " " + d(StrictMath.tan(x)) + " " + d(StrictMath.asin(x)) + " " + d(StrictMath.acos(x)) + " " + d(StrictMath.atan(x))); break;
            case 16: r("StrictMath exp/log " + d(x), () -> d(StrictMath.exp(x)) + " " + d(StrictMath.expm1(x)) + " " + d(StrictMath.log(x)) + " " + d(StrictMath.log10(x)) + " " + d(StrictMath.log1p(x))); break;
            case 17: r("StrictMath hyperbolic " + d(x), () -> d(StrictMath.sinh(x)) + " " + d(StrictMath.cosh(x)) + " " + d(StrictMath.tanh(x))); break;
            case 18: r("StrictMath.pow " + d(x) + " " + d(y), () -> d(StrictMath.pow(x, y)) + " " + d(StrictMath.pow(x, 2)) + " " + d(StrictMath.pow(2, y))); break;
            case 19: r("Math trig " + d(x), () -> near(Math.sin(x), StrictMath.sin(x)) + " " + near(Math.cos(x), StrictMath.cos(x)) + " " + near(Math.tan(x), StrictMath.tan(x)) + " " + d(Math.asin(x)) + " " + d(Math.acos(x)) + " " + d(Math.atan(x)) + " " + d(Math.atan2(x, y))); break;
            case 20: r("Math exp/log " + d(x), () -> d(Math.exp(x)) + " " + d(Math.expm1(x)) + " " + d(Math.log(x)) + " " + d(Math.log10(x)) + " " + d(Math.log1p(x))); break;
            case 21: r("Math hyperbolic/pow " + d(x) + " " + d(y), () -> d(Math.sinh(x)) + " " + d(Math.cosh(x)) + " " + d(Math.tanh(x)) + " " + d(Math.pow(x, y))); break;
            case 22: r("toDegrees/toRadians/clamp " + d(x), () -> d(Math.toDegrees(x)) + " " + d(Math.toRadians(x)) + " " + d(Math.clamp(x, Math.min(y, z), Math.max(y, z)))); break;
            default: {
                float a = fv(), b = fv();
                String t = text();
                r("Float " + f(a) + " " + f(b) + " \"" + t + "\"", () -> {
                    String p;
                    try {
                        p = f(Float.parseFloat(t)) + " " + f(Float.valueOf(t));
                    } catch (NumberFormatException e) {
                        p = e.toString();
                    }
                    return Float.toString(a) + " " + Float.compare(a, b) + " " + Float.valueOf(a).equals(b) + " " + Float.floatToIntBits(a) + " " + f(Float.intBitsToFloat(Float.floatToIntBits(a))) + " " + Float.isNaN(a)
                        + " " + Float.valueOf(a).hashCode() + " " + Float.valueOf(a).intValue() + " " + Float.valueOf(a).doubleValue() + " " + Float.valueOf(a).floatValue() + " " + Float.valueOf(a).toString() + " " + p;
                });
            }
        }
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 35) {
                opInt();
            } else if (k < 60) {
                opLong();
            } else {
                opDouble();
            }
        }
        Out.flush();
    }
}
