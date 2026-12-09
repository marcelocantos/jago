package cases.basics_classes;

public class Main {
    static class Point {
        final int x;
        final int y;
        String label;

        Point(int x, int y) {
            this.x = x;
            this.y = y;
        }

        Point(int x, int y, String label) {
            this(x, y);
            this.label = label;
        }

        int dist2(Point other) {
            int dx = x - other.x;
            int dy = y - other.y;
            return dx * dx + dy * dy;
        }

        Point plus(Point o) {
            return new Point(x + o.x, y + o.y, label);
        }

        @Override
        public String toString() {
            return "(" + x + ", " + y + ")" + (label == null ? "" : " " + label);
        }

        @Override
        public boolean equals(Object o) {
            if (this == o) return true;
            if (!(o instanceof Point)) return false;
            Point p = (Point) o;
            return x == p.x && y == p.y;
        }

        @Override
        public int hashCode() {
            return 31 * x + y;
        }
    }

    static class Counter {
        private int count;
        private static int instances;

        Counter() {
            instances++;
        }

        void inc() {
            count++;
        }

        int get() {
            return count;
        }

        static int instances() {
            return instances;
        }
    }

    static String classify(int n) {
        if (n < 0) {
            return "negative";
        } else if (n == 0) {
            return "zero";
        } else if (n % 2 == 0) {
            return "even";
        }
        return "odd";
    }

    static int fib(int n) {
        return n < 2 ? n : fib(n - 1) + fib(n - 2);
    }

    static long sumTo(int n) {
        long total = 0;
        for (int i = 1; i <= n; i++) {
            total += i;
        }
        return total;
    }

    public static void main(String[] args) {
        Point a = new Point(1, 2);
        Point b = new Point(4, 6, "b");
        System.out.println(a);
        System.out.println(b);
        System.out.println(a.dist2(b));
        System.out.println(a.plus(b));
        System.out.println(b.plus(a));
        System.out.println(a.equals(new Point(1, 2)));
        System.out.println(a.equals(b));
        System.out.println(a.equals(null));
        System.out.println(a.equals("x"));
        System.out.println(a == a);
        System.out.println(a == new Point(1, 2));
        System.out.println(a.hashCode());
        System.out.println(a.label);
        System.out.println("label: " + a.label);
        Counter c1 = new Counter();
        Counter c2 = new Counter();
        c1.inc();
        c1.inc();
        c2.inc();
        System.out.println(c1.get() + " " + c2.get() + " " + Counter.instances());
        for (int n : new int[] {-3, 0, 4, 7}) {
            System.out.println(n + " is " + classify(n));
        }
        System.out.println(fib(20));
        System.out.println(sumTo(100000));
        int i = 0;
        while (i < 3) {
            System.out.print(i);
            i++;
        }
        System.out.println();
        do {
            System.out.print(i);
            i--;
        } while (i > 0);
        System.out.println();
        StringBuilder sb = new StringBuilder();
        for (int k = 0, m = 10; k < m; k += 3, m--) {
            sb.append(k).append(':').append(m).append(' ');
        }
        System.out.println(sb.toString().trim());
        Object o = a;
        System.out.println(o.toString());
        System.out.println(String.valueOf(o));
        Object nothing = null;
        System.out.println(String.valueOf(nothing));
        System.out.println("" + nothing);
        boolean flag = a.x > 0 && b.y > 5 || a.label != null;
        System.out.println(flag);
        System.out.println(!flag);
        char grade = 'B';
        System.out.println(grade);
        System.out.println("grade " + grade + (char) (grade + 1));
        double avg = (a.x + b.x) / 2;
        System.out.println(avg);
        double avg2 = (a.x + b.x) / 2.0;
        System.out.println(avg2);
        float f = 1.5f;
        System.out.println(f * 2);
        long big = 1L << 40;
        System.out.println(big);
        System.out.println(big + "");
    }
}
