package gen.bignum;

import gen.common.Out;
import gen.common.Rng;
import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.MathContext;
import java.math.RoundingMode;
import java.util.function.Supplier;

/**
 * BigDecimal, BigInteger, MathContext and RoundingMode: values of every
 * size and scale (negative scales, zeros with scales, values near the
 * long and double limits), every arithmetic operation under every
 * rounding mode and a range of precisions, the conversions to and from
 * primitives and strings, and the exceptions (division by zero,
 * non-terminating expansions, rounding necessary, overflowing scales).
 *
 * Arguments: seed, number of operations.
 */
public class Main {
    static Rng rng;
    static final BigDecimal[] decs = new BigDecimal[6];
    static final BigInteger[] ints = new BigInteger[6];

    static void r(String what, Supplier<Object> s) {
        Out.op(what);
        try {
            Out.val(s.get());
        } catch (Throwable t) {
            Out.ex(t);
        }
    }

    /** Pools only values whose scale later operations can rescale. */
    static BigDecimal keep(int s, BigDecimal v) {
        decs[s] = Math.abs((long) v.scale()) > 1000 || v.precision() > 120 ? newDec() : v;
        return v;
    }

    static String digits(int n) {
        StringBuilder b = new StringBuilder();
        b.append((char) ('1' + rng.nextInt(9)));
        for (int i = 1; i < n; i++) {
            int k = rng.nextInt(10);
            // Runs of 0s and 9s find carries and trailing zeros.
            b.append(k < 3 ? '0' : k < 6 ? '9' : (char) ('0' + rng.nextInt(10)));
        }
        return b.toString();
    }

    static BigInteger newInt() {
        int k = rng.nextInt(100);
        BigInteger v;
        if (k < 40) {
            v = BigInteger.valueOf(rng.between(-1000, 1000));
        } else if (k < 70) {
            v = BigInteger.valueOf(rng.nextLong() >> rng.nextInt(63));
        } else if (k < 90) {
            v = new BigInteger(digits(rng.between(1, 60)));
        } else {
            BigInteger[] edge = {BigInteger.ZERO, BigInteger.ONE, BigInteger.TWO, BigInteger.TEN,
                BigInteger.valueOf(Long.MAX_VALUE), BigInteger.valueOf(Long.MIN_VALUE),
                BigInteger.valueOf(Integer.MAX_VALUE), BigInteger.valueOf(Integer.MIN_VALUE),
                BigInteger.ONE.shiftLeft(64), BigInteger.ONE.shiftLeft(63)};
            v = edge[rng.nextInt(edge.length)];
        }
        return rng.chance(30) ? v.negate() : v;
    }

    static BigDecimal newDec() {
        int k = rng.nextInt(100);
        BigDecimal v;
        if (k < 35) {
            v = new BigDecimal(BigInteger.valueOf(rng.between(-100000, 100000)), rng.between(-3, 6));
        } else if (k < 60) {
            v = new BigDecimal(newInt(), rng.between(-20, 30));
        } else if (k < 75) {
            String[] s = {"0", "0.00", "0E+3", "1", "-1", "0.1", "0.5", "1.5", "2.5", "-2.5", "0.05", "9.995", "99.995", "1E+10", "1.000", "123.456",
                "1E-10", "5E-7", "3.14159265358979323846", "-0.001", "100", "1E2", "12345678901234567890.123456789"};
            v = new BigDecimal(s[rng.nextInt(s.length)]);
        } else if (k < 85) {
            double[] d = {0.1, 0.5, 2.5, 1.0 / 3, -1.25, 1e-7, 123456.789, 1e20, 4.35, 0.125};
            v = rng.chance(50) ? new BigDecimal(d[rng.nextInt(d.length)]) : BigDecimal.valueOf(d[rng.nextInt(d.length)]);
        } else {
            v = new BigDecimal(newInt(), rng.between(-400, 400));
        }
        return v;
    }

    static RoundingMode mode() {
        RoundingMode[] all = RoundingMode.values();
        return all[rng.nextInt(all.length)];
    }

    static MathContext mc() {
        int k = rng.nextInt(100);
        if (k < 10) {
            MathContext[] c = {MathContext.DECIMAL32, MathContext.DECIMAL64, MathContext.DECIMAL128, MathContext.UNLIMITED};
            return c[rng.nextInt(c.length)];
        }
        int p = k < 90 ? rng.between(0, 25) : rng.between(26, 80);
        return rng.chance(70) ? new MathContext(p, mode()) : new MathContext(p);
    }

    static int scale() {
        int k = rng.nextInt(100);
        if (k < 85) {
            return rng.between(-5, 12);
        }
        int[] edge = {100, -100, 1000, -1000, 40, -40};
        return edge[rng.nextInt(edge.length)];
    }

    static int slot() {
        return rng.nextInt(6);
    }

    static void opDec() {
        BigDecimal a = decs[slot()];
        BigDecimal b = decs[slot()];
        int s = slot();
        MathContext m = mc();
        RoundingMode rm = mode();
        int sc = scale();
        switch (rng.nextInt(53)) {
            case 0: r(a + ".add(" + b + ") -> " + s, () -> keep(s, a.add(b))); break;
            case 1: r(a + ".add(" + b + ", " + m + ") -> " + s, () -> keep(s, a.add(b, m))); break;
            case 2: r(a + ".subtract(" + b + ") -> " + s, () -> keep(s, a.subtract(b))); break;
            case 3: r(a + ".subtract(" + b + ", " + m + ")", () -> a.subtract(b, m)); break;
            case 4: r(a + ".multiply(" + b + ") -> " + s, () -> keep(s, a.multiply(b))); break;
            case 5: r(a + ".multiply(" + b + ", " + m + ") -> " + s, () -> keep(s, a.multiply(b, m))); break;
            case 6: r(a + ".divide(" + b + ")", () -> a.divide(b)); break;
            case 7: r(a + ".divide(" + b + ", " + m + ") -> " + s, () -> keep(s, a.divide(b, m))); break;
            case 8: r(a + ".divide(" + b + ", " + rm + ")", () -> a.divide(b, rm)); break;
            case 9: r(a + ".divide(" + b + ", " + sc + ", " + rm + ") -> " + s, () -> keep(s, a.divide(b, sc, rm))); break;
            case 10: {
                int legacy = rng.between(-1, 8);
                r(a + ".divide(" + b + ", " + legacy + ")", () -> a.divide(b, legacy));
                break;
            }
            case 11: {
                int legacy = rng.between(-1, 8);
                r(a + ".divide(" + b + ", " + sc + ", " + legacy + ")", () -> a.divide(b, sc, legacy));
                break;
            }
            case 12: r(a + ".divideAndRemainder(" + b + ")", () -> {
                BigDecimal[] qr = a.divideAndRemainder(b);
                return qr[0] + " " + qr[1];
            }); break;
            case 13: r(a + ".divideToIntegralValue(" + b + ")", () -> a.divideToIntegralValue(b)); break;
            case 14: r(a + ".remainder(" + b + ")", () -> a.remainder(b)); break;
            case 15: {
                int n0 = rng.chance(80) ? rng.between(-2, 12) : rng.between(-1000, 1000000000);
                // A large power is computed only when its scale overflows
                // (the JDK throws before computing) or the value is zero.
                int n = n0 > 1000 && a.signum() != 0 && Math.abs((long) a.scale() * n0) <= Integer.MAX_VALUE ? 1000 / a.precision() : n0;
                r(a + ".pow(" + n + ")", () -> {
                    BigDecimal p = a.pow(n);
                    return p.precision() > 200 ? "precision " + p.precision() + " scale " + p.scale() : p;
                });
                break;
            }
            case 16: r(a + ".round(" + m + ") -> " + s, () -> keep(s, a.round(m))); break;
            case 17: r(a + ".setScale(" + sc + ")", () -> a.setScale(sc)); break;
            case 18: r(a + ".setScale(" + sc + ", " + rm + ") -> " + s, () -> keep(s, a.setScale(sc, rm))); break;
            case 19: {
                int legacy = rng.between(-1, 8);
                r(a + ".setScale(" + sc + ", " + legacy + ")", () -> a.setScale(sc, legacy));
                break;
            }
            case 20: r(a + ".compareTo(" + b + ")", () -> a.compareTo(b) + " " + a.equals(b) + " " + a.max(b) + " " + a.min(b)); break;
            case 21: r(a + " basics", () -> a.abs() + " " + a.negate() + " " + a.plus() + " " + a.signum() + " " + a.scale() + " " + a.precision() + " " + a.unscaledValue() + " " + a.ulp() + " " + a.hashCode()); break;
            case 22: r(a + " strings", () -> a.toString() + " " + a.toPlainString().length() + " " + a.toEngineeringString()); break;
            case 23: r(a + ".toPlainString()", () -> {
                String p = a.toPlainString();
                return p.length() > 300 ? "length " + p.length() : p;
            }); break;
            case 24: r(a + ".stripTrailingZeros() -> " + s, () -> keep(s, a.stripTrailingZeros())); break;
            case 25: r(a + " to primitives", () -> a.intValue() + " " + a.longValue() + " " + a.doubleValue() + " " + a.floatValue()); break;
            case 26: r(a + ".intValueExact()", () -> a.intValueExact()); break;
            case 27: r(a + ".longValueExact()", () -> a.longValueExact()); break;
            case 28: r(a + ".toBigInteger()", () -> {
                if (a.scale() < -500) {
                    return "too large";
                }
                return a.toBigInteger();
            }); break;
            case 29: {
                int n = rng.chance(80) ? rng.between(-12, 12) : scale();
                r(a + ".movePointLeft(" + n + ")", () -> a.movePointLeft(n));
                break;
            }
            case 30: {
                int n = rng.chance(80) ? rng.between(-12, 12) : scale();
                r(a + ".movePointRight(" + n + ") -> " + s, () -> keep(s, a.movePointRight(n)));
                break;
            }
            case 31: {
                int n = rng.chance(80) ? rng.between(-12, 12) : scale();
                r(a + ".scaleByPowerOfTen(" + n + ")", () -> a.scaleByPowerOfTen(n));
                break;
            }
            case 32: {
                String t = text();
                r("new BigDecimal(\"" + t + "\") -> " + s, () -> keep(s, new BigDecimal(t)));
                break;
            }
            case 33: {
                double d = dbl();
                r("new BigDecimal(" + d + ")", () -> new BigDecimal(d));
                break;
            }
            case 34: {
                double d = dbl();
                r("BigDecimal.valueOf(" + d + ") -> " + s, () -> keep(s, BigDecimal.valueOf(d)));
                break;
            }
            case 35: {
                long v = rng.nextLong() >> rng.nextInt(64);
                r("BigDecimal.valueOf(" + v + ")", () -> BigDecimal.valueOf(v));
                break;
            }
            case 36: {
                long v = rng.nextLong() >> rng.nextInt(64);
                int sc2 = scale();
                r("BigDecimal.valueOf(" + v + ", " + sc2 + ") -> " + s, () -> keep(s, BigDecimal.valueOf(v, sc2)));
                break;
            }
            case 37: {
                int v = rng.between(-100000, 100000);
                long w = rng.nextLong() >> rng.nextInt(64);
                r("new BigDecimal(" + v + ") / (" + w + ")", () -> new BigDecimal(v) + " " + new BigDecimal(w));
                break;
            }
            case 38: {
                BigInteger i = ints[slot()];
                r("new BigDecimal(" + i + ")", () -> new BigDecimal(i) + " " + new BigDecimal(i, sc));
                break;
            }
            case 39: r("constants", () -> BigDecimal.ZERO + " " + BigDecimal.ONE + " " + BigDecimal.TWO + " " + BigDecimal.TEN); break;
            case 40: r(m + " context", () -> m.getPrecision() + " " + m.getRoundingMode() + " " + m.equals(mc()) + " " + m.toString()); break;
            case 41: {
                int p = rng.between(-2, 40);
                r("new MathContext(" + p + ", " + rm + ")", () -> new MathContext(p, rm));
                break;
            }
            case 42: {
                int v = rng.between(-1, 8);
                r("RoundingMode.valueOf(" + v + ")", () -> RoundingMode.valueOf(v));
                break;
            }
            case 43: {
                String[] names = {"UP", "DOWN", "CEILING", "FLOOR", "HALF_UP", "HALF_DOWN", "HALF_EVEN", "UNNECESSARY", "half_up", "ROUND"};
                String n = names[rng.nextInt(names.length)];
                r("RoundingMode.valueOf(\"" + n + "\")", () -> RoundingMode.valueOf(n));
                break;
            }
            case 44: r("RoundingMode constants", () -> RoundingMode.UP + " " + RoundingMode.DOWN + " " + RoundingMode.CEILING + " " + RoundingMode.FLOOR + " " + RoundingMode.HALF_UP + " " + RoundingMode.HALF_DOWN + " " + RoundingMode.HALF_EVEN + " " + RoundingMode.UNNECESSARY + " " + RoundingMode.values().length); break;
            case 45: r("MathContext constants", () -> MathContext.DECIMAL32 + " " + MathContext.DECIMAL64 + " " + MathContext.DECIMAL128 + " " + MathContext.UNLIMITED); break;
            case 46: {
                BigDecimal small = new BigDecimal(BigInteger.valueOf(rng.between(-1000, 1000)), rng.between(-2, 4));
                r(a + ".divide(" + small + ", " + rm + ")", () -> a.divide(small, rm));
                break;
            }
            case 47: {
                BigDecimal small = new BigDecimal(BigInteger.valueOf(rng.between(-1000, 1000)), rng.between(-2, 4));
                r(a + ".divide(" + small + ") (exact)", () -> a.divide(small));
                break;
            }
            case 48: r(a + ".equals(" + b + ") hash", () -> a.equals(b) + " " + (a.hashCode() == b.hashCode()) + " " + a.equals("x") + " " + a.equals(null)); break;
            case 49: {
                BigDecimal p = new BigDecimal(BigInteger.valueOf(rng.between(-30000, 30000)), rng.between(0, 5));
                RoundingMode rm2 = mode();
                int sc2 = rng.between(0, 3);
                r(p + ".setScale(" + sc2 + ", " + rm2 + ")", () -> p.setScale(sc2, rm2));
                break;
            }
            case 50: {
                BigDecimal p = new BigDecimal(BigInteger.valueOf(rng.between(-30000, 30000)), rng.between(0, 5));
                MathContext m2 = new MathContext(rng.between(1, 4), mode());
                r(p + ".round(" + m2 + ")", () -> p.round(m2));
                break;
            }
            case 51: {
                int big = rng.chance(50) ? Integer.MAX_VALUE - rng.nextInt(3) : Integer.MIN_VALUE + rng.nextInt(3);
                BigDecimal x = new BigDecimal(ints[slot()], big);
                BigDecimal y = new BigDecimal(ints[slot()], rng.chance(50) ? big : -big);
                int n = rng.between(-4, 4);
                r("extreme " + x + " / " + y + " by " + n, () -> x.scale() + " " + x.precision() + " " + x.signum() + " " + x.negate() + " " + x.stripTrailingZeros() + " " + x.toEngineeringString() + " " + x.compareTo(y) + " " + x.equals(y) + " " + x.scaleByPowerOfTen(n));
                break;
            }
            default: r(a + ".remainder/divideToIntegralValue by small", () -> {
                BigDecimal small = BigDecimal.valueOf(rng.between(-7, 7), rng.between(0, 2));
                return small + ": " + a.remainder(small) + " " + a.divideToIntegralValue(small);
            });
        }
    }

    static String text() {
        String[] s = {"1", "-0", "+5", "1.", ".5", "1e3", "1E-3", "1.5E+2", "-1.50e-02", "0x10", "", "1e", "e1", "1..2", "1,5", " 1", "1E2147483647", "1E-2147483649",
            "١٢٣", "1_000", "00012.300", "-.0", "123456789012345678901234567890.0987654321", "9E999999999", "1E+999999999"};
        return s[rng.nextInt(s.length)];
    }

    static double dbl() {
        double[] d = {0.0, -0.0, 0.1, 0.2, 0.3, 1.0 / 3, 2.0 / 3, 1e-10, 1e300, Double.MIN_VALUE, Double.MAX_VALUE, 123456.789, -2.5,
            Double.NaN, Double.POSITIVE_INFINITY, 4.35, 1.005, 100.0, 1e16, 9007199254740993.0, 0.07};
        return rng.chance(70) ? d[rng.nextInt(d.length)] : (rng.nextDouble() - 0.5) * Math.pow(10, rng.between(-20, 20));
    }

    static void opInt() {
        BigInteger a = ints[slot()];
        BigInteger b = ints[slot()];
        int s = slot();
        switch (rng.nextInt(26)) {
            case 0: r(a + ".add(" + b + ") -> " + s, () -> ints[s] = a.add(b)); break;
            case 1: r(a + ".subtract(" + b + ") -> " + s, () -> ints[s] = a.subtract(b)); break;
            case 2: r(a + ".multiply(" + b + ") -> " + s, () -> ints[s] = trim(a.multiply(b))); break;
            case 3: r(a + ".divide(" + b + ") -> " + s, () -> ints[s] = a.divide(b)); break;
            case 4: r(a + ".remainder(" + b + ")", () -> a.remainder(b)); break;
            case 5: r(a + ".mod(" + b + ")", () -> a.mod(b)); break;
            case 6: {
                BigInteger e = BigInteger.valueOf(rng.between(-3, 300));
                BigInteger m = rng.chance(80) ? BigInteger.valueOf(rng.between(-5, 100000)) : b;
                r(a + ".modPow(" + e + ", " + m + ")", () -> a.modPow(e, m));
                break;
            }
            case 7: {
                int n = rng.chance(90) ? rng.between(-2, 40) : rng.between(-100, 100000);
                r(a + ".pow(" + n + ")", () -> {
                    if (n > 1000) {
                        return "skip";
                    }
                    return trim(a.pow(n));
                });
                break;
            }
            case 8: r(a + ".gcd(" + b + ")", () -> a.gcd(b)); break;
            case 9: r(a + ".compareTo(" + b + ")", () -> a.compareTo(b) + " " + a.equals(b) + " " + a.max(b) + " " + a.min(b) + " " + a.equals("1")); break;
            case 10: r(a + " basics", () -> a.abs() + " " + a.negate() + " " + a.signum() + " " + a.bitLength() + " " + a.hashCode()); break;
            case 11: r(a + " to primitives", () -> a.intValue() + " " + a.longValue() + " " + a.doubleValue()); break;
            case 12: r(a + ".intValueExact()", () -> a.intValueExact()); break;
            case 13: r(a + ".longValueExact()", () -> a.longValueExact()); break;
            case 14: {
                int n = rng.chance(90) ? rng.between(-70, 70) : rng.between(-100000, 100000);
                r(a + ".shiftLeft(" + n + ")", () -> trim(a.shiftLeft(n)));
                break;
            }
            case 15: {
                int n = rng.chance(90) ? rng.between(-70, 70) : rng.between(-100000, 100000);
                r(a + ".shiftRight(" + n + ") -> " + s, () -> ints[s] = trim(a.shiftRight(n)));
                break;
            }
            case 16: r(a + ".sqrt()", () -> a.sqrt()); break;
            case 17: {
                int radix = rng.chance(80) ? new int[] {2, 8, 10, 16, 36}[rng.nextInt(5)] : rng.between(-1, 40);
                r(a + ".toString(" + radix + ")", () -> a.toString(radix) + " " + a.toString()); break;
            }
            case 18: {
                String t = intText();
                r("new BigInteger(\"" + t + "\") -> " + s, () -> ints[s] = new BigInteger(t));
                break;
            }
            case 19: {
                String t = intText();
                int radix = rng.chance(70) ? new int[] {2, 8, 10, 16, 36}[rng.nextInt(5)] : rng.between(0, 40);
                r("new BigInteger(\"" + t + "\", " + radix + ")", () -> new BigInteger(t, radix));
                break;
            }
            case 20: {
                long v = rng.nextLong() >> rng.nextInt(64);
                r("BigInteger.valueOf(" + v + ") -> " + s, () -> ints[s] = BigInteger.valueOf(v));
                break;
            }
            case 21: {
                BigInteger p = BigInteger.valueOf(rng.between(-10, 100000));
                int cert = rng.between(-1, 50);
                r(p + ".isProbablePrime(" + cert + ")", () -> p.isProbablePrime(cert));
                break;
            }
            case 22: r("constants", () -> BigInteger.ZERO + " " + BigInteger.ONE + " " + BigInteger.TWO + " " + BigInteger.TEN); break;
            case 23: r(a + ".divide/remainder small", () -> {
                BigInteger small = BigInteger.valueOf(rng.between(-9, 9));
                return small + ": " + a.divide(small) + " " + a.remainder(small) + " " + a.mod(small.abs().add(BigInteger.ONE));
            }); break;
            case 24: {
                BigDecimal d = decs[slot()];
                r(d + ".toBigInteger() -> " + s, () -> {
                    if (d.scale() < -500) {
                        return "too large";
                    }
                    return ints[s] = trim(d.toBigInteger());
                });
                break;
            }
            default: r(a + ".hashCode/equals", () -> a.hashCode() + " " + a.equals(b) + " " + a.equals(a.add(BigInteger.ZERO))); break;
        }
    }

    /** Keeps values printable: very large ones are cut to their low 200 bits. */
    static BigInteger trim(BigInteger v) {
        if (v.bitLength() > 400) {
            return v.shiftRight(v.bitLength() - 200);
        }
        return v;
    }

    static String intText() {
        String[] s = {"0", "-0", "+7", "123456789012345678901234567890", "-99", "ff", "FF", "z", "Z1", "", "-", "+", "1_0", " 1", "١٢", "0x1f", "1e3", "--1", "+-1", "007"};
        return s[rng.nextInt(s.length)];
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int i = 0; i < 6; i++) {
            decs[i] = newDec();
            ints[i] = newInt();
        }
        for (int n = 0; n < ops; n++) {
            if (rng.chance(15)) {
                int s = slot();
                if (rng.chance(50)) {
                    decs[s] = newDec();
                } else {
                    ints[s] = newInt();
                }
            }
            if (rng.chance(70)) {
                opDec();
            } else {
                opInt();
            }
        }
        Out.flush();
    }
}
