package cases.printf_rounding_reviewer;

public class Main {
    public static void main(String[] args) {
        double[] halves = {0.5, 1.5, 2.5, 3.5, -0.5, -1.5, -2.5, 0.25, 0.15, 0.05, 1.25, 1.35, 0.0, -0.0};
        for (double v : halves) {
            System.out.println("v=" + v
                + " %.0f=" + String.format("%.0f", v)
                + " %.1f=" + String.format("%.1f", v)
                + " %.2f=" + String.format("%.2f", v)
                + " %.1e=" + String.format("%.1e", v)
                + " %.2g=" + String.format("%.2g", v));
        }

        double[] specials = {Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, 1234567.89, -1234567.89, 0.000012345, 0.00012345, 1e6, 1e5};
        for (double v : specials) {
            System.out.println("s=" + v
                + " |%f=" + String.format("%f", v)
                + " |%e=" + String.format("%e", v)
                + " |%E=" + String.format("%E", v)
                + " |%g=" + String.format("%g", v)
                + " |%G=" + String.format("%G", v));
        }

        // Flags: +, space, 0, -, comma, parens, #
        System.out.println("flags1: [" + String.format("%+010.2f", 42.5) + "] [" + String.format("% 10.2f", 42.5) + "] [" + String.format("%-10.2f", 42.5) + "]");
        System.out.println("flags2: [" + String.format("%,.2f", 1234567.89) + "] [" + String.format("%(,.2f", -1234.5) + "] [" + String.format("%#.0f", 5.0) + "]");
        System.out.println("flags3: [" + String.format("%010.2f", -42.5) + "] [" + String.format("%(010.2f", -42.5) + "]");
    }
}
