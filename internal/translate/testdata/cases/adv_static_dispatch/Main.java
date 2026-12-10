package cases.adv_static_dispatch;

// Overload resolution happens at compile time on static types; overriding
// at run time on the dynamic type; static methods are hidden, not
// overridden; fields are not virtual.
public class Main {
    static class A {
        String f = "A.f";
        static String s() { return "A.s"; }
        String v() { return "A.v"; }
        String o(Object x) { return "A.o(Object)"; }
        String o(String x) { return "A.o(String)"; }
    }
    static class B extends A {
        String f = "B.f";
        static String s() { return "B.s"; }
        @Override String v() { return "B.v"; }
        @Override String o(Object x) { return "B.o(Object)"; }
    }
    static String p(long x) { return "long"; }
    static String p(Integer x) { return "Integer"; }
    static String p(int... x) { return "varargs"; }
    static String q(Object o) { return "Object"; }
    static String q(String s) { return "String"; }

    public static void main(String[] args) {
        A ab = new B();
        Object str = "s";
        System.out.println(ab.f + " " + ((B) ab).f + " " + ab.v() + " " + ab.o(str) + " " + ab.o("s") + " " + ab.o((Object) "s"));
        System.out.println(A.s() + " " + B.s());
        System.out.println(p(1) + " " + p(Integer.valueOf(1)) + " " + p() + " " + p(1, 2));
        System.out.println(q(null) + " " + q(str) + " " + q((String) null));
    }
}
