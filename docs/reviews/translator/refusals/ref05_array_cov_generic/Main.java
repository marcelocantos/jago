package cases.ref05_array_cov_generic;
public class Main {
    static <T> T first(T[] a) { return a[0]; }
    public static void main(String[] args) { System.out.println(first(new String[]{"a"})); }
}
