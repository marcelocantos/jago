package cases.records;

import java.util.HashSet;
import java.util.List;
import java.util.Set;

public class Main {
    record Point(int x, int y) {
        static final Point ORIGIN = new Point(0, 0);

        Point {
            if (x < 0 || y < 0) {
                throw new IllegalArgumentException("negative: " + x + "," + y);
            }
        }

        Point(int both) {
            this(both, both);
        }

        double dist() {
            return Math.sqrt(x * x + y * y);
        }

        Point withX(int nx) {
            return new Point(nx, y);
        }
    }

    record Named(String name, List<String> tags, double weight, boolean active, char grade, long id) {
    }

    record Range(int lo, int hi) {
        Range {
            if (lo > hi) {
                int t = lo;
                lo = hi;
                hi = t;
            }
        }

        public int lo() {
            return lo - 0;
        }

        @Override
        public String toString() {
            return lo + ".." + hi;
        }
    }

    record Wrapper<T>(T value) {
        boolean has() {
            return value != null;
        }
    }

    interface Shape {
        double area();
    }

    record Circle(double r) implements Shape {
        public double area() {
            return Math.PI * r * r;
        }
    }

    public static void main(String[] args) {
        Point p = new Point(3, 4);
        System.out.println(p);
        System.out.println(p.x() + " " + p.y() + " " + p.dist());
        System.out.println(p.equals(new Point(3, 4)));
        System.out.println(p.equals(new Point(4, 3)));
        System.out.println(p.hashCode() == new Point(3, 4).hashCode());
        System.out.println(p.hashCode());
        System.out.println(new Point(5));
        System.out.println(p.withX(9));
        System.out.println(Point.ORIGIN);
        try {
            new Point(-1, 2);
        } catch (IllegalArgumentException e) {
            System.out.println(e.getMessage());
        }
        Named n = new Named("n", List.of("a", "b"), 1.5, true, 'A', 99L);
        System.out.println(n);
        System.out.println(n.hashCode());
        System.out.println(n.equals(new Named("n", List.of("a", "b"), 1.5, true, 'A', 99L)));
        System.out.println(new Named(null, null, 0, false, 'z', 0));
        System.out.println(new Named(null, null, 0, false, 'z', 0).hashCode());
        Range r = new Range(9, 2);
        System.out.println(r + " " + r.lo() + " " + r.hi());
        Wrapper<String> w = new Wrapper<>("v");
        Wrapper<String> empty = new Wrapper<>(null);
        String v = w.value();
        System.out.println(v + " " + w.has() + " " + empty.has() + " " + w + " " + empty);
        Set<Point> set = new HashSet<>();
        set.add(p);
        set.add(new Point(3, 4));
        set.add(new Point(1, 1));
        System.out.println(set.size());
        Shape s = new Circle(1);
        System.out.println(s.area());
        System.out.println(s);
        System.out.println(new Circle(0.0).equals(new Circle(-0.0)));
        System.out.println(new Circle(Double.NaN).equals(new Circle(Double.NaN)));
        Object o = p;
        if (o instanceof Point q && q.x() == 3) {
            System.out.println("matched " + q.y());
        }
        System.out.println(p.getClass().getSimpleName() + " " + p.getClass().isRecord());
    }
}
