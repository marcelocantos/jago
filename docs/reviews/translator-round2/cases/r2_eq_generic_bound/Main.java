package cases.r2_eq_generic_bound;

/** == on a type variable bounded by an application type must stay reference equality. */
public class Main {
    interface Shape {}
    static class Sq implements Shape {
        final int n;
        Sq(int n) { this.n = n; }
    }
    static <T extends Sq> boolean sameSq(T a, T b) { return a == b; }
    static <T extends Shape> boolean sameShape(T a, T b) { return a == b; }

    public static void main(String[] args) {
        Sq a = new Sq(1), b = new Sq(1);
        System.out.println(sameSq(a, a) + " " + sameSq(a, b));
        System.out.println(sameShape(a, a) + " " + sameShape(a, b) + " " + sameShape(b, a));
        Shape s = a;
        System.out.println((s == a) + " " + (s != b));
    }
}
