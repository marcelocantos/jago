package cases.r2_f1_iface_chain;

/** F1 variation: interface super calls two levels up, not the round-1 diamond. */
public class Main {
    interface A {
        default String tag() { return "A"; }
    }
    interface B extends A {
        @Override default String tag() { return "B>" + A.super.tag(); }
    }
    interface C extends B {
        @Override default String tag() { return "C>" + B.super.tag(); }
    }
    static class D implements C {}

    public static void main(String[] args) {
        C c = new D();
        System.out.println(c.tag());
        A a = c;
        System.out.println(a.tag());
    }
}
