package cases.adv_object_methods;

import java.util.Objects;

// equals and hashCode contracts through Objects helpers, hashCode of
// null-containing arrays via Objects.hash, getClass of arrays and nested
// classes, and toString of an object whose class overrides nothing.
public class Main {
    static class Pt {
        final int x, y;
        Pt(int x, int y) { this.x = x; this.y = y; }
        @Override public boolean equals(Object o) { return o instanceof Pt p && p.x == x && p.y == y; }
        @Override public int hashCode() { return Objects.hash(x, y); }
    }
    static class Plain { }

    public static void main(String[] args) {
        Pt a = new Pt(1, 2), b = new Pt(1, 2);
        System.out.println(a.equals(b) + " " + (a == b) + " " + (a.hashCode() == b.hashCode()) + " " + a.hashCode());
        System.out.println(Objects.equals(null, null) + " " + Objects.equals(a, null) + " " + Objects.hash((Object) null) + " " + Objects.hash() + " " + Objects.hashCode(null));
        System.out.println(new int[0].getClass().getName() + " " + new String[0][0].getClass().getSimpleName() + " " + Pt.class.getName() + " " + Plain.class.getSimpleName());
        System.out.println(Objects.requireNonNullElse(null, "else") + " " + Objects.toString(null, "dflt"));
        try { Objects.requireNonNull(null, "must"); } catch (NullPointerException e) { System.out.println(e.getMessage()); }
    }
}
