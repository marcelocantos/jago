package cases.object_methods;

import java.util.ArrayList;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;

public class Main {
    static class Plain {
        int x;
    }

    static class Point implements Cloneable {
        final int x, y;
        int[] data = {1, 2};

        Point(int x, int y) {
            this.x = x;
            this.y = y;
        }

        @Override
        public boolean equals(Object o) {
            if (this == o) {
                return true;
            }
            if (!(o instanceof Point)) {
                return false;
            }
            Point p = (Point) o;
            return x == p.x && y == p.y;
        }

        @Override
        public int hashCode() {
            return 31 * x + y;
        }

        @Override
        public String toString() {
            return "(" + x + "," + y + ")";
        }

        @Override
        public Point clone() {
            try {
                Point p = (Point) super.clone();
                p.data = data.clone();
                return p;
            } catch (CloneNotSupportedException e) {
                throw new AssertionError(e);
            }
        }
    }

    static class Point3 extends Point {
        final int z;

        Point3(int x, int y, int z) {
            super(x, y);
            this.z = z;
        }

        @Override
        public boolean equals(Object o) {
            return super.equals(o) && (!(o instanceof Point3 p) || p.z == z);
        }

        @Override
        public String toString() {
            return super.toString() + "^" + z;
        }
    }

    static class BadHash {
        final String id;

        BadHash(String id) {
            this.id = id;
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof BadHash b && b.id.equals(id);
        }

        @Override
        public int hashCode() {
            return 1;
        }

        @Override
        public String toString() {
            return id;
        }
    }

    static class OnlyEquals {
        final int v;

        OnlyEquals(int v) {
            this.v = v;
        }

        @Override
        public boolean equals(Object o) {
            return o instanceof OnlyEquals e && e.v == v;
        }
    }

    public static void main(String[] args) {
        Plain a = new Plain(), b = new Plain();
        Plain same = a;
        String text = a.toString();
        System.out.println(a.equals(b) + " " + a.equals(same) + " " + (a == same) + " " + (a.hashCode() == same.hashCode()) + " " + (a.hashCode() == a.hashCode()) + " " + text.startsWith("cases.object_methods.Main$Plain@") + " " + text.equals(a.toString()) + " " + (text.substring(text.indexOf('@') + 1).equals(Integer.toHexString(a.hashCode()))) + " " + a.getClass().getName() + " " + a.getClass().getSimpleName() + " " + (a.getClass() == b.getClass()) + " " + (a.getClass() == Plain.class) + " " + (System.identityHashCode(a) == a.hashCode()) + " " + a.equals(null) + " " + Objects.equals(a, same) + Objects.equals(null, null) + Objects.equals(a, null));
        Point p = new Point(1, 2), q = new Point(1, 2), r = new Point3(1, 2, 3);
        Set<Point> points = new HashSet<>(List.of(p));
        Map<Point, String> names = new HashMap<>();
        names.put(p, "p");
        names.put(q, "q");
        System.out.println(p.equals(q) + " " + (p == q) + " " + (p.hashCode() == q.hashCode()) + " " + p + " " + r + " " + p.equals(r) + r.equals(p) + " " + points.contains(q) + points.contains(r) + points.add(q) + " " + names + " " + names.size() + " " + List.of(p, q).indexOf(new Point(1, 2)) + " " + new ArrayList<>(List.of(p)).remove(q) + " " + Objects.hash(1, 2) + " " + Objects.hash(p, null, "s") + " " + Objects.hashCode(null) + Objects.hashCode(p) + " " + Objects.toString(p) + Objects.toString(null) + " " + Objects.requireNonNullElse(null, "else") + " " + Objects.isNull(p) + Objects.nonNull(p) + " " + Objects.compare("a", "b", String::compareTo));
        Point c = p.clone();
        c.data[0] = 99;
        int[] arr = {1, 2, 3};
        int[] arrClone = arr.clone();
        arrClone[0] = 9;
        String[][] grid = {{"a"}, {"b"}};
        String[][] shallow = grid.clone();
        shallow[0][0] = "changed";
        shallow[1] = new String[] {"new"};
        System.out.println((c != p) + " " + c.equals(p) + " " + p.data[0] + c.data[0] + " " + (c.getClass() == Point.class) + " " + r.clone().getClass().getSimpleName() + " " + ((Point3) r.clone()).z + " " + arr[0] + arrClone[0] + " " + grid[0][0] + grid[1][0] + " " + (arr.equals(arrClone)) + " " + arr.getClass().getSimpleName() + " " + (arr.clone().length));
        Set<BadHash> bad = new HashSet<>();
        for (String id : new String[] {"c", "a", "b", "a", "d", "c"}) {
            bad.add(new BadHash(id));
        }
        Set<OnlyEquals> broken = new HashSet<>();
        OnlyEquals one = new OnlyEquals(1);
        broken.add(one);
        Map<BadHash, Integer> counts = new HashMap<>();
        for (String id : new String[] {"x", "y", "x", "z", "x"}) {
            counts.merge(new BadHash(id), 1, Integer::sum);
        }
        System.out.println(bad + " " + bad.size() + " " + bad.contains(new BadHash("d")) + " " + broken.contains(one) + " " + new OnlyEquals(1).equals(one) + " " + counts + " " + counts.get(new BadHash("x")));
        Object o = "str";
        Object n = 5;
        Object nul = null;
        System.out.println(o.equals("str") + " " + n.equals(5) + " " + o.hashCode() + " " + n.hashCode() + " " + o.getClass().getName() + " " + n.getClass().getSimpleName() + " " + (nul instanceof Object) + " " + String.valueOf(nul) + " " + (o instanceof Comparable) + " " + Boolean.TRUE.hashCode() + " " + Character.valueOf('a').hashCode() + " " + Long.valueOf(1L << 40).hashCode() + " " + Double.valueOf(1.5).hashCode() + " " + List.of(1, 2).hashCode() + " " + Map.of("a", 1).hashCode() + " " + new int[0].getClass().getName() + " " + String[].class.getName() + " " + int.class.getName() + " " + Integer.class.getName());
        try {
            nul.toString();
        } catch (NullPointerException e) {
            System.out.println(e.getMessage());
        }
    }
}
