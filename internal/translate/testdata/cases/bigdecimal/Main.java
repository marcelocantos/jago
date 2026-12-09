package cases.bigdecimal;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.MathContext;
import java.math.RoundingMode;
import java.util.HashSet;
import java.util.Set;
import java.util.TreeSet;

public class Main {
    public static void main(String[] args) {
        BigDecimal a = new BigDecimal("10.25");
        BigDecimal b = new BigDecimal("3");
        System.out.println(a.add(b) + " " + a.subtract(b) + " " + a.multiply(b) + " " + a.negate() + " " + a.abs());
        System.out.println(a.divide(b, 5, RoundingMode.HALF_UP) + " " + a.divide(b, RoundingMode.DOWN) + " " + a.divide(new BigDecimal("4")));
        try {
            a.divide(b);
        } catch (ArithmeticException e) {
            System.out.println(e.getMessage());
        }
        try {
            a.divide(BigDecimal.ZERO);
        } catch (ArithmeticException e) {
            System.out.println(e.getMessage());
        }
        System.out.println(a.scale() + " " + a.precision() + " " + a.unscaledValue() + " " + a.signum());
        System.out.println(a.setScale(1, RoundingMode.HALF_UP) + " " + a.setScale(1, RoundingMode.HALF_EVEN) + " " + a.setScale(1, RoundingMode.HALF_DOWN) + " " + a.setScale(4));
        BigDecimal half = new BigDecimal("2.5");
        BigDecimal nhalf = new BigDecimal("-2.5");
        for (RoundingMode m : RoundingMode.values()) {
            if (m == RoundingMode.UNNECESSARY) {
                continue;
            }
            System.out.println(m + " " + half.setScale(0, m) + " " + nhalf.setScale(0, m) + " " + new BigDecimal("1.1").setScale(0, m) + " " + new BigDecimal("-1.7").setScale(0, m));
        }
        try {
            a.setScale(1);
        } catch (ArithmeticException e) {
            System.out.println(e.getMessage());
        }
        System.out.println(new BigDecimal("1.10").equals(new BigDecimal("1.1")) + " " + new BigDecimal("1.10").compareTo(new BigDecimal("1.1")) + " " + new BigDecimal("1.10").hashCode() + " " + new BigDecimal("1.1").hashCode());
        System.out.println(new BigDecimal("1.10").stripTrailingZeros() + " " + new BigDecimal("100").stripTrailingZeros() + " " + new BigDecimal("100").stripTrailingZeros().toPlainString() + " " + new BigDecimal("0.000").stripTrailingZeros());
        System.out.println(new BigDecimal("1E+3") + " " + new BigDecimal("1E+3").toPlainString() + " " + new BigDecimal("0.0000001") + " " + new BigDecimal("0.000001") + " " + new BigDecimal("123.456e-10") + " " + new BigDecimal("-0.00") + " " + new BigDecimal("1e-7").toPlainString());
        System.out.println(BigDecimal.valueOf(2.5) + " " + BigDecimal.valueOf(0.1) + " " + new BigDecimal(0.1) + " " + BigDecimal.valueOf(100) + " " + BigDecimal.valueOf(12345, 3) + " " + BigDecimal.valueOf(1e20) + " " + BigDecimal.valueOf(1.0));
        System.out.println(new BigDecimal(42) + " " + new BigDecimal(42L).scale() + " " + BigDecimal.TEN.pow(3) + " " + new BigDecimal("1.5").pow(2) + " " + BigDecimal.ONE.add(BigDecimal.ZERO));
        System.out.println(a.max(b) + " " + a.min(b) + " " + a.remainder(b) + " " + a.divideToIntegralValue(b) + " " + a.movePointLeft(3) + " " + a.movePointRight(1) + " " + a.movePointRight(4));
        System.out.println(a.intValue() + " " + a.longValue() + " " + a.doubleValue() + " " + new BigDecimal("1e30").longValue() + " " + new BigDecimal("0.1").doubleValue() + " " + a.toBigInteger());
        System.out.println(new BigDecimal("123.456").round(new MathContext(4)) + " " + new BigDecimal("999.99").round(new MathContext(3)) + " " + BigDecimal.ONE.divide(b, MathContext.DECIMAL32) + " " + BigDecimal.ONE.divide(new BigDecimal("8"), MathContext.DECIMAL64) + " " + new BigDecimal("2").divide(b, new MathContext(5, RoundingMode.UP)));
        BigDecimal total = BigDecimal.ZERO;
        for (String price : new String[] {"19.99", "5.01", "0.10"}) {
            total = total.add(new BigDecimal(price));
        }
        BigDecimal tax = total.multiply(new BigDecimal("0.0825")).setScale(2, RoundingMode.HALF_UP);
        System.out.println(total + " " + tax + " " + total.add(tax));
        Set<BigDecimal> set = new HashSet<>();
        set.add(new BigDecimal("2.0"));
        set.add(new BigDecimal("2.00"));
        Set<BigDecimal> sorted = new TreeSet<>(set);
        System.out.println(set.size() + " " + sorted.size());
        System.out.println(String.format("%.2f|%10.3f|%s", new BigDecimal("3.14159"), new BigDecimal("2.5"), new BigDecimal("1.50")));
        try {
            new BigDecimal("abc");
        } catch (NumberFormatException e) {
            System.out.println("NFE");
        }
        BigInteger x = new BigInteger("123456789012345678901234567890");
        BigInteger y = BigInteger.valueOf(987654321);
        System.out.println(x.add(y) + " " + x.multiply(y) + " " + x.divide(y) + " " + x.mod(y) + " " + x.pow(2) + " " + x.negate().abs().equals(x));
        System.out.println(x.compareTo(y) + " " + x.hashCode() + " " + y.hashCode() + " " + x.signum() + " " + y.longValue() + " " + x.longValue() + " " + x.bitLength() + " " + BigInteger.TEN.gcd(BigInteger.valueOf(4)));
        System.out.println(new BigDecimal(x, 5) + " " + new BigDecimal(x).hashCode() + " " + new BigDecimal("-123456789012345678901234567890.5").hashCode());
    }
}
