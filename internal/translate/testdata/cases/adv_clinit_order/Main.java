package cases.adv_clinit_order;

// Static initialisation order: a class is initialised on first active
// use, superclass first, interfaces with defaults when their implementing
// class is; reading a constant does not initialise; a static method call
// does; an array creation does not.
public class Main {
    static StringBuilder log = new StringBuilder();
    static class A { static { log.append("A "); } static int a = 1; static final int K = 7; static void touch() {} }
    static class B extends A { static { log.append("B "); } static int b = 2; }
    interface I { int X = mark("I "); default void d() {} }
    static class C implements I { static { log.append("C "); } }
    static int mark(String s) { log.append(s); return 1; }
    static class D { static { log.append("D "); } static D[] none() { return null; } }
    static class E { static int v = F.w + 1; static { log.append("E" + v + " "); } }
    static class F { static int w = E.v + 10; static { log.append("F" + w + " "); } }

    public static void main(String[] args) {
        System.out.println(A.K + " [" + log + "]");
        B[] arr = new B[3];
        System.out.println(arr.length + " [" + log + "]");
        System.out.println(B.b + " [" + log + "]");
        new C().d();
        System.out.println("[" + log + "]");
        int x = I.X;
        System.out.println("[" + log + "]");
        D[] d = new D[1];
        System.out.println("[" + log + "]");
        System.out.println(E.v + " " + F.w + " [" + log + "]");
    }
}
