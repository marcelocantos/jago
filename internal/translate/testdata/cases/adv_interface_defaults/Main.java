package cases.adv_interface_defaults;

// Default methods: a class method wins over a default; the more specific
// interface's default wins; Iface.super.m() picks one; a static interface
// method is not inherited; private interface methods.
public class Main {
    interface A { default String who() { return "A"; } static String st() { return "A.st"; } }
    interface B extends A { default String who() { return "B" + helper(); } private String helper() { return "!"; } }
    interface C extends A { default String who() { return "C"; } }
    static class D implements B, C { public String who() { return B.super.who() + C.super.who(); } }
    static class E implements B { }
    static class Base { public String who() { return "Base"; } }
    static class F extends Base implements C { }

    public static void main(String[] args) {
        System.out.println(new D().who() + " " + new E().who() + " " + new F().who() + " " + A.st());
        A a = new E();
        System.out.println(a.who());
    }
}
