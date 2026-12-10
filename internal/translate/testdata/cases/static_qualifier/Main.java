package cases.static_qualifier;

// Round 3 finding 1: a static member named through an expression. JLS
// 15.11.1 and 15.12.4.1 evaluate the expression, with its side effects
// and exceptions, and discard its value without a null check.
public class Main {
    static int x = 3;
    static int[] arr = {10, 20, 30};
    static volatile long v = 7;
    static final int K = 41;
    static String s = "s";
    static int calls;

    enum E { A, B }

    static Main q(String tag) {
        System.out.print("[" + tag + "]");
        calls++;
        return null;
    }

    static Main bump() {
        x += 100;
        return new Main();
    }

    static int sm(int a) {
        System.out.print("(sm " + a + ")");
        return a + x;
    }

    static void sv(String a) {
        System.out.print("(sv " + a + ")");
    }

    static E e(String tag) {
        System.out.print("<" + tag + ">");
        return E.A;
    }

    static int arg(String tag, int v) {
        System.out.print("{" + tag + "}");
        return v;
    }

    int inst = 5;
    final int IK = 9;
    final String IS = "is";

    void instanceForms() {
        System.out.println(this.x + ":" + Main.this.x);
        this.x++;
        Main.this.x--;
        System.out.println(x);
    }

    static class Holder {
        static int count;
        static { System.out.print("<clinit Holder>"); }
        static Holder make() { System.out.print("<make>"); return null; }
    }

    public static void main(String[] args) {
        System.out.println(q("inc").x++);
        System.out.println(x);
        System.out.println(++q("pre").x);
        q("cmp").x += arg("rhs", 5);
        System.out.println(x);
        q("asg").x = arg("val", 1);
        System.out.println(x);
        System.out.println(q("read").x + arg("plus", 2));
        System.out.println((q("paren")).x);
        System.out.println(q("arr").arr[1]++);
        q("arrc").arr[2] *= arg("mul", 2);
        System.out.println(arr[1] + "," + arr[2]);
        System.out.println(q("vol").v++ + ":" + v);
        System.out.println(q("const").K);
        System.out.println(q("str").s + q("str2").s.length());
        System.out.println(bump().x);
        System.out.println(q("call").sm(arg("a", 1)));
        q("void").sv("x");
        System.out.println();
        System.out.println(e("enum").B);
        System.out.println(q("hold").calls);
        System.out.println(Holder.make().count++);
        System.out.println(Holder.count);
        new Main().instanceForms();
        Integer boxed = null;
        System.out.println(boxed.MAX_VALUE);
        String n = null;
        System.out.println(n.valueOf(12));
        int[] none = null;
        Main[] ms = new Main[1];
        try {
            System.out.println(ms[3].x);
        } catch (ArrayIndexOutOfBoundsException ex) {
            System.out.println("AIOOBE " + ex.getMessage());
        }
        try {
            ms[5].x++;
        } catch (ArrayIndexOutOfBoundsException ex) {
            System.out.println("AIOOBE " + ex.getMessage());
        }
        try {
            Object o = "str";
            System.out.println(((Main) o).x);
        } catch (ClassCastException ex) {
            System.out.println("CCE");
        }
        try {
            ((Main) null).sm(none[0]);
        } catch (NullPointerException ex) {
            System.out.println("NPE " + ex.getMessage());
        }
        System.out.println(ms[0].x + ":" + ms[0].sm(0));
        System.out.println(new Main().IK + new Main().IS);
        try {
            System.out.println(ms[0].IK);
        } catch (NullPointerException ex) {
            System.out.println("NPE " + ex.getMessage());
        }
        try {
            System.out.println(q("is").IS);
        } catch (NullPointerException ex) {
            System.out.println("NPE " + ex.getMessage());
        }
        System.out.println("calls " + calls);
    }
}
