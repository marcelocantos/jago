package cases.format_hex_float;

/** %a and %A: Double.toHexString's text, rounded to a precision. */
public class Main {
    public static void main(String[] args) {
        double[] vs = {1.0, 0.5, 3.14159, -2.5, 0.1, 255.5, 1.0 / 3, 1e300, Double.MAX_VALUE, 2.2250738585072014E-308,
                1e-310, Double.MIN_VALUE, 4.9e-324 * 3, 0.0, -0.0, 12345.6789, 1.0000000000000002, 0.9999999999999999,
                Double.longBitsToDouble(0x3ff0000000000008L), Double.longBitsToDouble(0x3ff0000000000018L),
                Double.longBitsToDouble(0x3ff8000000000000L), Double.longBitsToDouble(0x3fffffffffffffffL),
                Double.longBitsToDouble(0x0008000000000001L), Double.longBitsToDouble(0x000fffffffffffffL), Double.NaN,
                Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY};
        String[] fmts = {"%a", "%.0a", "%.1a", "%.2a", "%.3a", "%.5a", "%.8a", "%.11a", "%.12a", "%.13a", "%.14a", "%A",
                "%.3A", "%20a", "%-20.4a|", "%+a", "% a", "%(a", "%020a", "%+020.2a", "% 020.3A", "%(020.1a", "%20A"};
        for (String f : fmts) {
            StringBuilder sb = new StringBuilder(f).append(" =>");
            for (double v : vs) {
                try {
                    sb.append(" [").append(String.format(f, v)).append("]");
                } catch (RuntimeException e) {
                    sb.append(" ").append(e.getClass().getSimpleName()).append(":").append(e.getMessage());
                    break;
                }
            }
            System.out.println(sb);
        }
        System.out.println(String.format("%a %.2a %A", 1.5f, 0.1f, 100f));
        System.out.println(String.format("%a|%10.3a|", Double.valueOf(6.25), Double.valueOf(-6.25)));
        try {
            System.out.println(String.format("%a", 5));
        } catch (RuntimeException e) {
            System.out.println(e.getClass().getSimpleName() + " " + e.getMessage());
        }
        try {
            System.out.println(String.format("%,a", 5.0));
        } catch (RuntimeException e) {
            System.out.println(e.getClass().getSimpleName() + " " + e.getMessage());
        }
    }
}
