package cases.adv_inner_outer;

// Inner classes: the enclosing instance is captured at creation through
// any expression; a null outer throws before the constructor; shadowed
// fields through Outer.this; an inner class of a subclass.
public class Main {
    int v;
    String tag;
    Main(int v, String tag) { this.v = v; this.tag = tag; }
    class Inner {
        int v = 100;
        String show() { return tag + ":" + v + ":" + Main.this.v; }
    }
    static Main make(String s) { System.out.print("[make " + s + "]"); return s == null ? null : new Main(s.length(), s); }

    public static void main(String[] args) {
        Main a = new Main(1, "a");
        Main.Inner i = a.new Inner();
        a.v = 2;
        System.out.println(i.show());
        System.out.println(make("bcd").new Inner().show());
        try { make(null).new Inner(); } catch (NullPointerException e) { System.out.println(" NPE outer"); }
        Main.Inner j = new Main(9, "z").new Inner();
        j.v = 5;
        System.out.println(j.show());
    }
}
