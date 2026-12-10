package cases.r2_eq_constants_null;

/** Compile-time String constants and null compares are encoded, not refused. */
public class Main {
    static final String AB = "a" + "b";
    static final String LIT = "lit";

    public static void main(String[] args) {
        System.out.println((AB == "ab") + " " + (LIT == "lit") + " " + ("xy" == "xy"));
        String n = null;
        Object o = null;
        System.out.println((n == null) + " " + (o == null) + " " + (LIT != null));
        System.out.println((AB != "a") + " " + ("ab" != "abc"));
    }
}
