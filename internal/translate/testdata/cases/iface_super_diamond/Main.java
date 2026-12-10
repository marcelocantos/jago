package cases.iface_super_diamond;

public class Main {
    interface A {
        default String tag() { return "A"; }
        default String onlyA() { return "onlyA"; }
    }

    interface B extends A {
        @Override default String tag() { return "B>" + A.super.tag(); }
    }

    interface C extends A {
        @Override default String tag() { return "C>" + A.super.tag(); }
    }

    static class Diamond implements B, C {
        @Override public String tag() {
            return "D[" + B.super.tag() + "," + C.super.tag() + "]";
        }
    }

    static class L1 {
        String chain() { return "L1"; }
        String hidden() { return "L1.hidden"; }
    }

    static class L2 extends L1 {
        @Override String chain() { return "L2>" + super.chain(); }
    }

    static class L3 extends L2 implements B {
        @Override public String chain() { return "L3>" + super.chain(); }
        @Override public String tag() { return "L3>" + B.super.tag(); }
        String callGrandparentViaSuper() { return super.hidden(); }
    }

    // Class method wins over interface default
    static class BaseTag {
        public String tag() { return "BaseTag"; }
    }
    static class SubWins extends BaseTag implements B {}

    public static void main(String[] args) {
        Diamond d = new Diamond();
        System.out.println("diamond: " + d.tag() + " " + d.onlyA());
        A asA = d;
        B asB = d;
        C asC = d;
        System.out.println("poly: " + asA.tag() + " " + asB.tag() + " " + asC.tag());

        L3 l3 = new L3();
        System.out.println("L3: " + l3.chain() + " | " + l3.tag() + " | " + l3.callGrandparentViaSuper());

        SubWins sw = new SubWins();
        B swB = sw;
        System.out.println("classWins: " + sw.tag() + " " + swB.tag());
    }
}
