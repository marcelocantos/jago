package cases.clinit_matrix;

/**
 * JLS 12.4: which classes and interfaces a class's initialisation
 * initialises, and in which order. Each scenario has interfaces of its
 * own, so that nothing is initialised before it is looked at: a
 * superclass chain, superinterfaces with and without default methods
 * (and with a private instance method), an interface reached by two
 * paths, interfaces of a superclass, interface initialisation
 * triggered by a static method, a static field read and a static
 * field write, and constants that trigger nothing.
 */
public class Main {
    static StringBuilder log = new StringBuilder();

    static int mark(String s) {
        log.append(s).append(' ');
        return s.length();
    }

    static void show(String what) {
        System.out.println(what + ": " + log);
        log.setLength(0);
    }

    // 1. No default methods anywhere: implementing does not initialise.
    interface P1 { int P = mark("P1"); }
    static class A1 implements P1 { static int X = mark("A1"); }

    // 2. A default method.
    interface D2 { int D = mark("D2"); default String d() { return "d"; } }
    static class A2 implements D2 { static int X = mark("A2"); }

    // 3. A sub-interface without defaults of one with a default.
    interface D3 { int D = mark("D3"); default String d() { return "d"; } }
    interface S3 extends D3 { int S = mark("S3"); }
    static class A3 implements S3 { static int X = mark("A3"); }

    // 4. A sub-interface with its own default of one with a default.
    interface D4 { int D = mark("D4"); default String d() { return "d"; } }
    interface S4 extends D4 { int S = mark("S4"); default String s() { return "s"; } }
    static class A4 implements S4 { static int X = mark("A4"); }

    // 5. Left to right over several, depth first, each interface once.
    interface R5 { int R = mark("R5"); default int r() { return 1; } }
    interface L5 extends R5 { int L = mark("L5"); default int l() { return 2; } }
    interface M5 extends R5 { int M = mark("M5"); }
    interface N5 { int N = mark("N5"); }
    interface O5 extends N5, L5 { int O = mark("O5"); default int o() { return 3; } }
    static class A5 implements M5, N5, O5, L5 { static int X = mark("A5"); }

    // 6. Only a static method: not a default method.
    interface S6 { int S = mark("S6"); static String s() { return "so"; } }
    static class A6 implements S6 { static int X = mark("A6"); }

    // 7. A private instance method (Java 9) counts as the JVM counts it.
    interface P7 { int P = mark("P7"); private String p() { return "p"; } }
    static class A7 implements P7 { static int X = mark("A7"); }

    // 8. An abstract method only.
    interface B8 { int B = mark("B8"); String a(); }
    static class A8 implements B8 { static int X = mark("A8"); public String a() { return "a"; } }

    // 9. A superclass chain with interfaces at each level.
    interface D9a { int D = mark("D9a"); default int a() { return 1; } }
    interface D9b { int D = mark("D9b"); default int b() { return 2; } }
    interface D9c { int D = mark("D9c"); default int c() { return 3; } }
    static class Base9 implements D9a { static int X = mark("Base9"); }
    static class Mid9 extends Base9 implements D9b { static int X = mark("Mid9"); }
    static class Leaf9 extends Mid9 implements D9c { static int X = mark("Leaf9"); }

    // 10. Classes with no static initialiser of their own between the
    // class and an interface that has one.
    interface D10 { int D = mark("D10"); default int dn() { return 1; } }
    static class Quiet10 implements D10 { }
    static class Quieter10 extends Quiet10 { }
    static class Child10 extends Quieter10 { static int X = mark("Child10"); }

    // 11. The same interface through the superclass and directly.
    interface D11 { int D = mark("D11"); default int d() { return 1; } }
    static class Base11 { static int X = mark("Base11"); }
    static class Sub11 extends Base11 implements D11 { static int X = mark("Sub11"); }

    // 12. A static method of a class triggers its interfaces too.
    interface D12 { int D = mark("D12"); default int d() { return 1; } }
    static class A12 implements D12 { static int X = mark("A12"); static int sm() { return 12; } }

    // 13. An interface's own triggers.
    interface T13 { int T = mark("T13"); int K = 7; String KS = "ks"; static int sm() { return 3; } }
    interface W13 { Object[] BOX = new Object[] { mark("W13") }; }
    interface U13 extends T13 { int U = mark("U13"); }

    // 14. Constants.
    static class Consts { static final int K = 4; static final String S = "s"; static { mark("Consts"); } }
    static class NotConst { static final int K = Math.abs(-1); static { mark("NotConst"); } }

    // 15. A default-method interface that is initialised already.
    interface D15 { int D = mark("D15"); default int d() { return 1; } }
    static class A15 implements D15 { static int X = mark("A15"); }

    public static void main(String[] args) {
        System.out.println("consts " + Consts.K + Consts.S + " " + T13.K + T13.KS);
        show("14 consts");
        System.out.println(NotConst.K);
        show("14 not-const");
        new A1();
        show("1 plain");
        System.out.println(new A2().d());
        show("2 default");
        System.out.println(A3.X);
        show("3 sub-of-default, by a static read");
        new A4();
        show("4 sub-default");
        new A5();
        show("5 several");
        new A6();
        show("6 static only");
        new A7();
        show("7 private instance");
        new A8();
        show("8 abstract only");
        new Leaf9();
        show("9 chain");
        new Child10();
        show("10 quiet classes");
        new Quiet10();
        show("10 again");
        new Sub11();
        show("11 superclass then interface");
        System.out.println(A12.sm());
        show("12 static method");
        System.out.println(T13.sm());
        show("13 interface static method");
        System.out.println(W13.BOX.length);
        show("13 interface field read");
        System.out.println(U13.U);
        show("13 sub-interface field read");
        System.out.println(D15.D);
        show("15 interface first");
        new A15();
        show("15 then the class");
    }
}
