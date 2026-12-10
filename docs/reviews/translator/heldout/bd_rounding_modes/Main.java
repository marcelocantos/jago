package cases.bd_rounding_modes;

import java.math.*;

public class Main {
    public static void main(String[] args) {
        String[] vals = {"2.5", "2.4", "2.6", "1.5", "0.5", "0.0", "-0.5", "-1.5", "-2.5", "-2.4", "-2.6", "2.0"};
        RoundingMode[] modes = {
            RoundingMode.UP, RoundingMode.DOWN, RoundingMode.CEILING, RoundingMode.FLOOR,
            RoundingMode.HALF_UP, RoundingMode.HALF_DOWN, RoundingMode.HALF_EVEN, RoundingMode.UNNECESSARY
        };
        for (String s : vals) {
            BigDecimal bd = new BigDecimal(s);
            StringBuilder sb = new StringBuilder(s).append(":");
            for (RoundingMode m : modes) {
                try {
                    sb.append(" ").append(m.name()).append("=").append(bd.setScale(0, m));
                } catch (ArithmeticException e) {
                    sb.append(" ").append(m.name()).append("=EX(").append(e.getMessage()).append(")");
                }
            }
            System.out.println(sb);
        }

        // Division with rounding modes on positive & negative ties
        BigDecimal five = new BigDecimal("5");
        BigDecimal negFive = new BigDecimal("-5");
        BigDecimal two = new BigDecimal("2");
        for (RoundingMode m : modes) {
            if (m == RoundingMode.UNNECESSARY) continue;
            System.out.println("div " + m + ": 5/2=" + five.divide(two, 0, m) + " -5/2=" + negFive.divide(two, 0, m));
        }
    }
}
