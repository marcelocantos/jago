package cases.r2_svc_money;

import java.math.BigDecimal;
import java.math.MathContext;
import java.math.RoundingMode;

/** Money arithmetic under an explicit MathContext. */
public class Main {
    public static void main(String[] args) {
        MathContext mc = new MathContext(4, RoundingMode.HALF_EVEN);
        BigDecimal price = new BigDecimal("10.00");
        BigDecimal qty = new BigDecimal("3");
        System.out.println(price.divide(qty, mc));
        System.out.println(price.multiply(new BigDecimal("1.015"), mc));
        System.out.println(new BigDecimal("2.5").divide(new BigDecimal("0.3"), 2, RoundingMode.HALF_UP));
        System.out.println(new BigDecimal("1.2300").stripTrailingZeros());
        System.out.println(new BigDecimal("-0.00").setScale(2, RoundingMode.UNNECESSARY));
        try {
            System.out.println(new BigDecimal("1").divide(new BigDecimal("3")));
        } catch (Throwable t) {
            System.out.println(t.getClass().getName());
        }
    }
}
