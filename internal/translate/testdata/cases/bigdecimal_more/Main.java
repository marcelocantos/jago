package cases.bigdecimal_more;

import java.math.BigDecimal;
import java.math.BigInteger;
import java.math.MathContext;
import java.math.RoundingMode;
import java.util.ArrayList;
import java.util.List;
import java.util.TreeSet;

public class Main {
    public static void main(String[] args) {
        BigDecimal a = new BigDecimal("123.4500");
        BigDecimal b = new BigDecimal("0.007");
        System.out.println(a.add(b) + " " + a.subtract(b) + " " + a.multiply(b) + " " + a.negate() + " " + a.abs() + " " + a.scale() + " " + a.precision() + " " + a.unscaledValue() + " " + a.signum() + " " + a.stripTrailingZeros() + " " + a.stripTrailingZeros().scale() + " " + a.toPlainString() + " " + a.toEngineeringString() + " " + a.setScale(1, RoundingMode.HALF_UP) + " " + a.setScale(6) + " " + a.movePointLeft(3) + " " + a.movePointRight(2) + " " + a.scaleByPowerOfTen(2) + " " + a.pow(2) + " " + a.ulp() + " " + a.plus() + " " + a.max(b) + " " + a.min(b));
        for (RoundingMode mode : RoundingMode.values()) {
            StringBuilder sb = new StringBuilder(mode + ":");
            for (String v : new String[] {"2.5", "-2.5", "1.1", "-1.1", "1.6", "-1.6", "5.5", "1.0"}) {
                try {
                    sb.append(' ').append(new BigDecimal(v).setScale(0, mode));
                } catch (ArithmeticException e) {
                    sb.append(" !");
                }
            }
            System.out.println(sb);
        }
        System.out.println(new BigDecimal("10").divide(new BigDecimal("4")) + " " + new BigDecimal("1").divide(new BigDecimal("8")) + " " + new BigDecimal("10").divide(new BigDecimal("3"), 5, RoundingMode.HALF_EVEN) + " " + new BigDecimal("10").divide(new BigDecimal("3"), RoundingMode.DOWN) + " " + new BigDecimal("10").divide(new BigDecimal("3"), MathContext.DECIMAL32) + " " + new BigDecimal("1.00").divide(new BigDecimal("3"), new MathContext(4, RoundingMode.CEILING)) + " " + new BigDecimal("7").remainder(new BigDecimal("2.5")) + " " + new BigDecimal("-7").remainder(new BigDecimal("3")) + " " + new BigDecimal("7.5").divideToIntegralValue(new BigDecimal("2")) + " " + java.util.Arrays.toString(new BigDecimal("7.5").divideAndRemainder(new BigDecimal("2"))) + " " + new BigDecimal("100").divide(new BigDecimal("0.5")));
        for (String op : new String[] {"nonterminating", "zero", "exact", "setScale", "parse", "parse2", "longExact"}) {
            try {
                switch (op) {
                    case "nonterminating" -> System.out.println(BigDecimal.ONE.divide(new BigDecimal("3")));
                    case "zero" -> System.out.println(BigDecimal.ONE.divide(BigDecimal.ZERO));
                    case "exact" -> System.out.println(new BigDecimal("1.5").intValueExact());
                    case "setScale" -> System.out.println(new BigDecimal("1.25").setScale(1));
                    case "parse" -> System.out.println(new BigDecimal("1.2.3"));
                    case "parse2" -> System.out.println(new BigDecimal(""));
                    default -> System.out.println(new BigDecimal("1e30").longValueExact());
                }
            } catch (ArithmeticException | NumberFormatException e) {
                System.out.println(op + ": " + e.getClass().getSimpleName() + ": " + e.getMessage());
            }
        }
        System.out.println(new BigDecimal("2.0").equals(new BigDecimal("2.00")) + " " + new BigDecimal("2.0").compareTo(new BigDecimal("2.00")) + " " + new BigDecimal("2.0").hashCode() + " " + new BigDecimal("2.00").hashCode() + " " + new BigDecimal("-0.0").signum() + " " + new BigDecimal("0E-10") + " " + new BigDecimal("0E+3") + " " + new BigDecimal("1E+3") + " " + new BigDecimal("1E+3").toPlainString() + " " + new BigDecimal("12345E-7") + " " + new BigDecimal("0.0000001") + " " + new BigDecimal("0.00000012") + " " + new BigDecimal("1234567890123456789012345678901234567890.5") + " " + new BigDecimal("-1.50e2") + " " + new BigDecimal("+.5") + " " + new BigDecimal("5.").scale());
        System.out.println(BigDecimal.valueOf(0.1) + " " + new BigDecimal(0.1) + " " + BigDecimal.valueOf(100) + " " + BigDecimal.valueOf(12345, 3) + " " + BigDecimal.valueOf(1.0) + " " + BigDecimal.valueOf(1e10) + " " + new BigDecimal(1e10) + " " + new BigDecimal(42) + " " + new BigDecimal(42L).scale() + " " + BigDecimal.TEN.pow(20) + " " + BigDecimal.ZERO.equals(new BigDecimal("0")) + " " + BigDecimal.valueOf(2.50).doubleValue() + " " + new BigDecimal("3.999").intValue() + " " + new BigDecimal("-3.999").longValue() + " " + new BigDecimal("1e3").intValue() + " " + new BigDecimal("0.1").floatValue() + " " + new BigDecimal("123.456").round(new MathContext(4)) + " " + new BigDecimal("123.456").round(new MathContext(2, RoundingMode.UP)) + " " + new BigDecimal("0.000123456").round(new MathContext(3)) + " " + new BigDecimal("999.99").toBigInteger() + " " + new BigDecimal("1.10").add(new BigDecimal("2.205"), new MathContext(3)));
        List<BigDecimal> money = new ArrayList<>(List.of(new BigDecimal("19.99"), new BigDecimal("5.01"), new BigDecimal("100"), new BigDecimal("5.010")));
        BigDecimal total = BigDecimal.ZERO;
        for (BigDecimal m : money) {
            total = total.add(m);
        }
        BigDecimal tax = total.multiply(new BigDecimal("0.0825")).setScale(2, RoundingMode.HALF_EVEN);
        money.sort(null);
        System.out.println(total + " " + tax + " " + total.add(tax) + " " + money + " " + new TreeSet<>(money) + " " + money.contains(new BigDecimal("5.0100")) + " " + money.indexOf(new BigDecimal("5.010")) + " " + total.divide(BigDecimal.valueOf(money.size()), 2, RoundingMode.HALF_UP) + " " + money.stream().reduce(BigDecimal.ZERO, BigDecimal::add) + " " + money.stream().max(BigDecimal::compareTo).get());

        BigInteger x = new BigInteger("123456789012345678901234567890");
        BigInteger y = BigInteger.valueOf(987654321L);
        System.out.println(x.add(y) + " " + x.subtract(y) + " " + x.multiply(y) + " " + x.divide(y) + " " + x.mod(y) + " " + x.remainder(y.negate()) + " " + x.negate().mod(y) + " " + x.pow(3) + " " + y.gcd(BigInteger.valueOf(123456789)) + " " + x.signum() + " " + x.bitLength() + " " + x.compareTo(y) + " " + x.equals(new BigInteger("123456789012345678901234567890")) + " " + x.hashCode() + " " + y.intValue() + " " + x.longValue() + " " + x.toString(16) + " " + new BigInteger("ff", 16) + " " + BigInteger.TWO.shiftLeft(100) + " " + x.shiftRight(64) + " " + BigInteger.ONE.negate().shiftRight(3) + " " + y.isProbablePrime(10) + " " + BigInteger.valueOf(97).modPow(BigInteger.valueOf(5), BigInteger.valueOf(13)) + " " + x.max(y).equals(x) + " " + x.abs().negate().abs().equals(x) + " " + BigInteger.ZERO.signum() + " " + y.sqrt() + " " + new BigDecimal(x, 5) + " " + x.doubleValue());
        try {
            System.out.println(x.divide(BigInteger.ZERO));
        } catch (ArithmeticException e) {
            System.out.println(e.getMessage());
        }
        try {
            System.out.println(x.intValueExact());
        } catch (ArithmeticException e) {
            System.out.println(e.getMessage());
        }
    }
}
