package gen.bignumb;

import gen.common.Out;
import gen.common.Rng;
import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.MathContext;
import java.math.RoundingMode;
import java.util.function.Supplier;

/**
 * BigDecimal's division, rounding and scale operations at their edges,
 * which the bignum family reaches only by chance: results that sit on a
 * rounding boundary in every mode, quotients with exact and repeating
 * expansions and every preferred scale, a divisor or dividend of zero,
 * a precision far above or below the operands', operands whose scales
 * differ by thousands, scales at the limits of an int, square roots,
 * and the messages of every ArithmeticException.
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

    static String digits(int n) {
        StringBuilder b = new StringBuilder();
        b.append((char) ('1' + rng.nextInt(9)));
        for (int i = 1; i < n; i++) {
            int k = rng.nextInt(10);
            b.append(k < 3 ? '0' : k < 6 ? '9' : k < 8 ? '5' : (char) ('0' + rng.nextInt(10)));
        }
        return b.toString();
    }

    /** Unscaled values: small, on a decimal boundary, or long. */
    static BigInteger unscaled() {
        int k = rng.nextInt(100);
        BigInteger v;
        if (k < 30) {
            v = BigInteger.valueOf(rng.between(0, 30));
        } else if (k < 55) {
            v = new BigInteger(digits(rng.between(1, 8)));
        } else if (k < 75) {
            // A 5 followed by zeros, or nines: ties and carries.
            int n = rng.between(1, 12);
            v = rng.chance(50) ? new BigInteger("5" + "0".repeat(n)) : new BigInteger("9".repeat(n));
        } else if (k < 95) {
            v = new BigInteger(digits(rng.between(9, 60)));
        } else {
            v = new BigInteger(digits(rng.between(100, 300)));
        }
        return rng.chance(35) ? v.negate() : v;
    }

    static int smallScale() {
        return rng.between(-6, 14);
    }

    static BigDecimal dec() {
        int k = rng.nextInt(100);
        if (k < 6) {
            return new BigDecimal(BigInteger.ZERO, rng.between(-5, 5));
        }
        if (k < 14) {
            // Operands whose scales are far apart.
            return new BigDecimal(unscaled(), rng.between(-3000, 3000));
        }
        return new BigDecimal(unscaled(), smallScale());
    }

    /** A value with a scale at the limit of an int. */
    static BigDecimal edge() {
        BigInteger u = rng.chance(10) ? BigInteger.ZERO : unscaled();
        return new BigDecimal(u, rng.chance(50) ? Integer.MAX_VALUE - rng.nextInt(5) : Integer.MIN_VALUE + rng.nextInt(5));
    }

    static RoundingMode mode() {
        RoundingMode[] all = RoundingMode.values();
        return all[rng.nextInt(all.length)];
    }

    static MathContext mc() {
        int k = rng.nextInt(100);
        if (k < 8) {
            MathContext[] c = {MathContext.DECIMAL32, MathContext.DECIMAL64, MathContext.DECIMAL128, MathContext.UNLIMITED};
            return c[rng.nextInt(c.length)];
        }
        int p = k < 70 ? rng.between(1, 12) : k < 92 ? rng.between(13, 60) : rng.between(61, 400);
        return new MathContext(p, mode());
    }

    static int scale() {
        int k = rng.nextInt(100);
        if (k < 80) {
            return rng.between(-8, 16);
        }
        if (k < 95) {
            return rng.between(-5000, 5000);
        }
        return rng.chance(50) ? 100000 : -100000;
    }

    static int edgeScale() {
        int[] edge = {Integer.MAX_VALUE, Integer.MIN_VALUE, Integer.MAX_VALUE - 1, Integer.MIN_VALUE + 1, 100000, -100000};
        return edge[rng.nextInt(edge.length)];
    }

    /** a / b with a on the rounding boundary of b at a scale. */
    static void opTie() {
        BigInteger q = BigInteger.valueOf(rng.between(0, 5000));
        BigInteger d = BigInteger.valueOf(rng.between(1, 40) * 2);
        // q*d + d/2 divided by d is q + 0.5: a tie in every half mode.
        BigInteger n = q.multiply(d).add(d.shiftRight(1));
        if (rng.chance(50)) {
            n = n.negate();
        }
        BigDecimal a = new BigDecimal(n, rng.between(-2, 4));
        BigDecimal b = new BigDecimal(d, a.scale());
        RoundingMode m = mode();
        int sc = rng.between(-2, 3);
        MathContext c = new MathContext(rng.between(1, 6), m);
        final BigDecimal fa = a;
        r(a + ".divide(" + b + ", " + sc + ", " + m + ")", () -> fa.divide(b, sc, m));
        r(a + ".divide(" + b + ", " + c + ")", () -> fa.divide(b, c));
        r(a + ".divide(" + b + ", " + m + ")", () -> fa.divide(b, m));
    }

    static void opDiv() {
        BigDecimal a = dec();
        BigDecimal b = dec();
        MathContext m = mc();
        RoundingMode rm = mode();
        int sc = scale();
        switch (rng.nextInt(16)) {
            case 0: r(a + ".divide(" + b + ", " + m + ")", () -> a.divide(b, m)); break;
            case 1: r(a + ".divide(" + b + ", " + sc + ", " + rm + ")", () -> a.divide(b, sc, rm)); break;
            case 2: r(a + ".divide(" + b + ", " + rm + ")", () -> a.divide(b, rm)); break;
            case 3: r(a + ".divide(" + b + ")", () -> a.divide(b)); break;
            case 4: r(a + ".divideToIntegralValue(" + b + ")", () -> {
                BigDecimal q = a.divideToIntegralValue(b);
                return q.precision() > 200 ? "precision " + q.precision() + " scale " + q.scale() : q;
            }); break;
            case 5: r(a + ".remainder(" + b + ")", () -> {
                BigDecimal q = a.remainder(b);
                return q.precision() > 200 ? "precision " + q.precision() + " scale " + q.scale() : q;
            }); break;
            case 6: r(a + ".divideAndRemainder(" + b + ")", () -> {
                BigDecimal[] qr = a.divideAndRemainder(b);
                return qr[0].scale() + " " + qr[0].precision() + " " + qr[1].scale() + " " + qr[1].precision() + " " + qr[1].signum();
            }); break;
            case 7: r(a + ".round(" + m + ")", () -> a.round(m)); break;
            case 8: r(a + ".setScale(" + sc + ", " + rm + ")", () -> {
                BigDecimal q = a.setScale(sc, rm);
                return q.precision() > 200 ? "precision " + q.precision() + " scale " + q.scale() : q;
            }); break;
            case 9: r(a + ".setScale(" + sc + ")", () -> {
                BigDecimal q = a.setScale(sc);
                return q.precision() > 200 ? "precision " + q.precision() + " scale " + q.scale() : q;
            }); break;
            case 10: r(a + ".stripTrailingZeros()", () -> a.stripTrailingZeros()); break;
            case 11: r(a + ".add(" + b + ", " + m + ")", () -> a.add(b, m)); break;
            case 12: r(a + ".subtract(" + b + ", " + m + ")", () -> a.subtract(b, m)); break;
            case 13: r(a + ".multiply(" + b + ", " + m + ")", () -> a.multiply(b, m)); break;
            case 14: r(a + ".compareTo(" + b + ")", () -> a.compareTo(b) + " " + a.equals(b) + " " + a.max(b).scale() + " " + a.min(b).scale()); break;
            default: r(a + ".sqrt(" + m + ")", () -> a.sqrt(m)); break;
        }
    }

    /** Operations on scales at the limit of an int, where the JDK throws before it computes. */
    static void opEdge() {
        BigDecimal a = edge();
        BigDecimal b = rng.chance(50) ? edge() : dec();
        MathContext m = mc();
        switch (rng.nextInt(7)) {
            case 0: r(a + ".add(" + b + ")", () -> a.add(b)); break;
            case 1: r(a + ".subtract(" + b + ")", () -> a.subtract(b)); break;
            case 2: r(a + ".multiply(" + b + ")", () -> a.multiply(b)); break;
            case 3: r(a + ".multiply(" + b + ", " + m + ")", () -> a.multiply(b, m)); break;
            case 4: r(a + ".divide(" + b + ", " + m + ")", () -> a.divide(b, m)); break;
            case 5: r(a + ".divide(" + b + ")", () -> a.divide(b)); break;
            default: r(a + ".compareTo(" + b + ")", () -> a.compareTo(b) + " " + a.equals(b)); break;
        }
    }

    static void opScale() {
        BigDecimal a = rng.chance(60) ? edge() : dec();
        int n = rng.chance(50) ? edgeScale() : scale();
        switch (rng.nextInt(7)) {
            case 0: r(a + ".movePointLeft(" + n + ")", () -> a.movePointLeft(n)); break;
            case 1: r(a + ".movePointRight(" + n + ")", () -> a.movePointRight(n)); break;
            case 2: r(a + ".scaleByPowerOfTen(" + n + ")", () -> a.scaleByPowerOfTen(n)); break;
            case 3: r(a + ".negate/abs/plus", () -> a.negate().scale() + " " + a.abs().scale() + " " + a.plus()); break;
            case 4: r(a + ".toString", () -> a.toString() + " " + a.toEngineeringString()); break;
            case 5: r(a + ".ulp", () -> a.ulp()); break;
            default: r(a + ".precision", () -> a.precision() + " " + a.scale() + " " + a.signum() + " " + a.unscaledValue().bitLength()); break;
        }
    }

    static void opSqrt() {
        BigInteger sq = BigInteger.valueOf(rng.between(0, 400));
        BigDecimal a;
        int k = rng.nextInt(100);
        if (k < 40) {
            // A perfect square at an even scale: exact roots.
            BigInteger x = BigInteger.valueOf(rng.between(0, 3000));
            a = new BigDecimal(x.multiply(x), 2 * rng.between(-3, 6));
        } else if (k < 60) {
            a = new BigDecimal(sq, rng.between(-4, 8));
        } else {
            a = dec();
        }
        MathContext m = mc();
        BigDecimal fa = a;
        r(fa + ".sqrt(" + m + ")", () -> fa.sqrt(m));
    }

    public static void main(String[] args) {
        long seed = Long.parseLong(args[0]);
        int ops = Integer.parseInt(args[1]);
        rng = new Rng(seed);
        for (int n = 0; n < ops; n++) {
            int k = rng.nextInt(100);
            if (k < 8) {
                opTie();
            } else if (k < 66) {
                opDiv();
            } else if (k < 69) {
                opEdge();
            } else if (k < 88) {
                opScale();
            } else {
                opSqrt();
            }
        }
        Out.flush();
    }
}
