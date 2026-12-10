package cases.bd_eq_cmp_ctor;

import java.math.*;
import java.util.*;

public class Main {
    public static void main(String[] args) {
        BigDecimal a = new BigDecimal("1.0");
        BigDecimal b = new BigDecimal("1.00");
        BigDecimal c = new BigDecimal("1.0");
        System.out.println("eq=" + a.equals(b) + " eqSame=" + a.equals(c) + " cmp=" + a.compareTo(b));
        System.out.println("hash: a=" + a.hashCode() + " b=" + b.hashCode() + " same=" + (a.hashCode() == c.hashCode()));

        Set<BigDecimal> hs = new HashSet<>();
        hs.add(a); hs.add(b); hs.add(c);
        TreeSet<BigDecimal> ts = new TreeSet<>();
        ts.add(a); ts.add(b); ts.add(c);
        System.out.println("hs.size=" + hs.size() + " ts.size=" + ts.size());

        // double vs valueOf vs String construction
        System.out.println("new(0.1)=" + new BigDecimal(0.1));
        System.out.println("valueOf(0.1)=" + BigDecimal.valueOf(0.1));
        System.out.println("new(\"0.1\")=" + new BigDecimal("0.1"));
        System.out.println("new(-0.0)=" + new BigDecimal(-0.0) + " scale=" + new BigDecimal(-0.0).scale());
        try {
            new BigDecimal(Double.NaN);
        } catch (NumberFormatException e) {
            System.out.println("NaN: " + e.getClass().getSimpleName());
        }

        // MathContext
        MathContext mc5 = new MathContext(5, RoundingMode.HALF_UP);
        System.out.println("mc5 1/3=" + BigDecimal.ONE.divide(new BigDecimal("3"), mc5));
        System.out.println("DEC32=" + new BigDecimal("1.23456789", MathContext.DECIMAL32));
        System.out.println("DEC64=" + new BigDecimal("1.234567890123456789", MathContext.DECIMAL64));

        // precision, scale, unscaledValue, movePointLeft/Right
        BigDecimal x = new BigDecimal("123.450");
        System.out.println("prec=" + x.precision() + " scale=" + x.scale() + " unscaled=" + x.unscaledValue()
            + " left2=" + x.movePointLeft(2) + " right2=" + x.movePointRight(2) + " right5=" + x.movePointRight(5));
    }
}
