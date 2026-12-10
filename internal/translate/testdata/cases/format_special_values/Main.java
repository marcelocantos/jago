package cases.format_special_values;

/** NaN and the infinities under every floating conversion and flag. */
public class Main {
    public static void main(String[] args) {
        double[] vs = {Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY};
        String[] fmts = {"%f", "%e", "%E", "%g", "%G", "%a", "%A", "%10f", "%-10E|", "%10G", "%+f", "%+E", "% e", "% G", "%(f", "%(E", "%(G", "%010f", "%010E", "%,f", "%.2f", "%.3E", "%.0G", "%S", "%s", "%10s", "%.2s"};
        for (String f : fmts) {
            StringBuilder sb = new StringBuilder(f).append(" =>");
            for (double v : vs) {
                try {
                    sb.append(" [").append(String.format(f, v)).append("]");
                } catch (RuntimeException e) {
                    sb.append(" ").append(e.getClass().getSimpleName());
                }
            }
            System.out.println(sb);
        }
        float[] fs = {Float.NaN, Float.POSITIVE_INFINITY, Float.NEGATIVE_INFINITY};
        for (float v : fs) {
            System.out.println(String.format("%E %G %e %g %f", v, v, v, v, v));
        }
        float tenth = 0.1f;
        System.out.println(String.format("%.10f %.12e %.12g %f %e %g %s", tenth, tenth, tenth, tenth, tenth, tenth, tenth));
        System.out.println(String.format("%.10f %.12e %.12g %f %e %g %s", 3.3f, 3.3f, 3.3f, 3.3f, 3.3f, 3.3f, 3.3f));
        Double boxed = Double.NaN;
        System.out.println(String.format("%E|%G|%12E|%-12G|", boxed, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY, boxed));
        System.out.println(String.format("%E %e %G %g", 1.5e300, 1.5e-300, 0.0, 123456789.0));
    }
}
