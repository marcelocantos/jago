package cases.r2_varargs_app_refuse;

/** An application varargs of Object must not be given a copy of a String[]. */
public class Main {
    static void take(Object... xs) {
        xs[0] = "changed";
    }

    public static void main(String[] args) {
        String[] s = {"orig"};
        take(s);
        System.out.println(s[0]);
    }
}
