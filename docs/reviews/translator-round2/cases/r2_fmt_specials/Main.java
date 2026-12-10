package cases.r2_fmt_specials;

/** F9 variations: upper-case conversions of non-finite values, Float widening, valueOf. */
public class Main {
    public static void main(String[] args) {
        System.out.println(String.format("%E %G %A", Double.NaN, Double.NaN, Double.NaN));
        System.out.println(String.format("%e %g %a", Double.NaN, Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY));
        System.out.println(String.format("%E %G", Double.POSITIVE_INFINITY, Double.NEGATIVE_INFINITY));
        System.out.println(String.format("%f", 0.1f));
        System.out.println(Float.toString(0.1f));
        System.out.println(String.format("%s", 0.1));
        System.out.println(Double.toString(0.1));
        System.out.println(String.format("%s", Double.valueOf(0.1)));
        char[] cs = {'a', 'b', 'c'};
        System.out.println(String.valueOf(cs));
        System.out.println(String.valueOf(cs, 1, 2));
        System.out.println(String.format("%s", (Object) "ok"));
        System.out.println(String.format("%A", 2.0));
    }
}
