package cases.ref03_string_ternary_eq;
public class Main {
    static boolean cmp(boolean f, String a, String b, String c) { return (f ? a : b) == c; }
    public static void main(String[] args) { System.out.println(cmp(true, "a", "b", "a")); }
}
