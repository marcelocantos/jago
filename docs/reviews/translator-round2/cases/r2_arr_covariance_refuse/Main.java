package cases.r2_arr_covariance_refuse;

/** String[] used as Object[] must be diagnosed, not copied. */
public class Main {
    static void mutate(Object[] o) {
        o[0] = "changed";
    }

    public static void main(String[] args) {
        String[] s = {"orig", "keep"};
        mutate(s);
        System.out.println(s[0] + " " + s[1]);
        Object[] o = s;
        o[1] = Integer.valueOf(9);
        System.out.println(s[1]);
    }
}
