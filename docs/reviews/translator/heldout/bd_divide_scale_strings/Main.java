package cases.bd_divide_scale_strings;

import java.math.*;

public class Main {
    public static void main(String[] args) {
        // divide exact vs non-terminating
        System.out.println("1/4=" + new BigDecimal("1").divide(new BigDecimal("4")));
        System.out.println("1.00/4=" + new BigDecimal("1.00").divide(new BigDecimal("4")));
        try {
            new BigDecimal("1").divide(new BigDecimal("3"));
        } catch (ArithmeticException e) {
            System.out.println("1/3 EX: " + e.getMessage());
        }
        System.out.println("1/3 scale4=" + new BigDecimal("1").divide(new BigDecimal("3"), 4, RoundingMode.HALF_UP));

        // setScale positive, zero, negative
        BigDecimal n = new BigDecimal("12345.67");
        System.out.println("scale4=" + n.setScale(4, RoundingMode.UNNECESSARY));
        System.out.println("scale-2=" + n.setScale(-2, RoundingMode.HALF_UP) + " plain=" + n.setScale(-2, RoundingMode.HALF_UP).toPlainString());

        // stripTrailingZeros including 0.00!
        String[] zs = {"0", "0.0", "0.00", "0E+5", "100", "100.00", "1.200", "-0.000", "600.0"};
        for (String s : zs) {
            BigDecimal b = new BigDecimal(s).stripTrailingZeros();
            System.out.println("strip(" + s + ") -> str=" + b + " plain=" + b.toPlainString() + " eng=" + b.toEngineeringString() + " scale=" + b.scale());
        }

        // toString vs toPlainString vs toEngineeringString across exponents
        String[] exps = {"1E-6", "1E-7", "123E-8", "123E-9", "123E+5", "123E+6", "123E+7", "1234E+5", "0E-7", "0E+7", "-12.34E-5"};
        for (String s : exps) {
            BigDecimal b = new BigDecimal(s);
            System.out.println(s + " | str=" + b.toString() + " | plain=" + b.toPlainString() + " | eng=" + b.toEngineeringString());
        }
    }
}
