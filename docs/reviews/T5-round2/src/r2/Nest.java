package r2;

/**
 * Inner classes inside inner classes, and a static nested class whose
 * constructor's first parameter is the outer type.
 */
public class Nest {
    public final int id;

    public Nest(int id) {
        this.id = id;
    }

    public class Mid {
        public final int m;

        public Mid(int m) {
            this.m = m;
            tick("midInt");
        }

        public Mid(int m, String why) {
            this.m = m + why.length();
            tick("midIntStr");
        }

        public class Inner {
            public final long v;

            public Inner(int n) {
                this.v = n;
                tick("innerInt");
            }

            public Inner(int n, int extra) {
                this.v = (long) n + extra;
                tick("innerIntInt");
            }

            public Inner(long n) {
                this.v = n;
                tick("innerLong");
            }
        }
    }

    /** First parameter is the enclosing type. The class is static, so that parameter is not an outer instance. */
    public static class Trap {
        public final int n;

        public Trap(Nest outer, int n) {
            this.n = n + outer.id;
            tick("trapNestInt");
        }

        public Trap(int n) {
            this.n = n;
            tick("trapInt");
        }

        public Trap(Nest outer) {
            this.n = outer.id;
            tick("trapNest");
        }
    }

    static void tick(String tag) {
        tag.length();
    }
}
