package cases.obj_eq_hash_tostring;

import java.util.*;

public class Main {
    static class Plain {}
    static class SubPlain extends Plain {}

    static class Point {
        final int x, y;
        Point(int x, int y) { this.x = x; this.y = y; }
        @Override public boolean equals(Object o) {
            if (this == o) return true;
            if (!(o instanceof Point p)) return false;
            return x == p.x && y == p.y;
        }
        @Override public int hashCode() { return Objects.hash(x, y); }
        @Override public String toString() { return "Point(" + x + "," + y + ")"; }
    }

    public static void main(String[] args) {
        Plain p1 = new Plain();
        Plain p2 = new Plain();
        SubPlain sp = new SubPlain();
        System.out.println("default eq: " + p1.equals(p1) + " " + p1.equals(p2) + " " + p1.equals(null));
        System.out.println("getClass: " + (p1.getClass() == p2.getClass()) + " " + (p1.getClass() == sp.getClass()));
        System.out.println("isInstance: " + Plain.class.isInstance(p1) + " " + Plain.class.isInstance(sp) + " " + SubPlain.class.isInstance(p1) + " " + Plain.class.isInstance(null));
        System.out.println("getSuperclass: " + sp.getClass().getSuperclass().getSimpleName() + " " + p1.getClass().getSuperclass().getSimpleName() + " " + Object.class.getSuperclass());
        System.out.println("cast ok: " + (Plain.class.cast(sp) == sp) + " null=" + (Plain.class.cast(null) == null));
        try {
            SubPlain.class.cast(p1);
        } catch (ClassCastException e) {
            System.out.println("cast fail: " + e.getClass().getSimpleName());
        }

        Point a = new Point(3, 4);
        Point b = new Point(3, 4);
        Point c = new Point(4, 3);
        System.out.println("point eq: " + a.equals(b) + " " + a.equals(c) + " hash=" + a.hashCode() + "==" + b.hashCode() + " str=" + a);
        System.out.println("Objects.eq: " + Objects.equals(null, null) + " " + Objects.equals(a, null) + " " + Objects.equals(a, b));
        System.out.println("Objects.toString: " + Objects.toString(null) + " " + Objects.toString(null, "fb") + " " + Objects.toString(a, "fb"));
        try {
            Objects.requireNonNull(null, "must not be null");
        } catch (NullPointerException e) {
            System.out.println("reqNN: " + e.getMessage());
        }
    }
}
