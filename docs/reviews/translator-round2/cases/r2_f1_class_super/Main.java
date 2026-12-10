package cases.r2_f1_class_super;

/** F1 variation: a class body calls an interface super, beside an interface that also does. */
public class Main {
    interface A {
        default String tag(String x) { return "A" + x; }
    }
    interface B extends A {
        @Override default String tag(String x) { return "B>" + A.super.tag(x); }
    }
    static class C implements B {
        @Override public String tag(String x) { return "C>" + B.super.tag(x); }
    }

    public static void main(String[] args) {
        System.out.println(new C().tag("!"));
        B b = new C();
        System.out.println(b.tag("?"));
    }
}
