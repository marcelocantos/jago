package r4;

/** Records: explicit canonical, compact, alternate constructors,
 *  empty, generic, nested, a local record, and a local class that
 *  captures. */
public class Records {
    public record Canon(String name, int n) {
        public Canon(String name, int n) {
            this.name = name;
            this.n = n;
        }
    }

    public record Compact(String name, int n) {
        public Compact {
            if (n < 0) {
                n = 0;
            }
        }
    }

    public record Extra(String name, int n) {
        public Extra(String name) {
            this(name, 1);
        }

        public Extra() {
            this("x");
        }
    }

    public record Empty() {}

    public record Generic<T>(T value) {}

    public record Nested(Compact inner, String label) {}

    static Object localRecord(int x, String s) {
        record Local(String name, int n) {
            int v() {
                return n + name.length();
            }

            Local(String name) {
                this(name, 0);
            }
        }
        return new Local(s, x);
    }

    static int localClass(int x, String s) {
        class Local {
            final String name;

            Local(String name) {
                this.name = name;
            }

            Local(String name, int n) {
                this(name);
                tick(n);
            }

            int v() {
                return name.length() + x + s.length();
            }
        }
        return new Local(s, x).v();
    }

    int instanceLocal(int x, String s) {
        final int y = x + 1;
        class Local {
            Local(int n) {
                tick(n + x + y + s.length());
            }

            Local(String t, int n) {
                this(n);
                tick(t.length());
            }
        }
        return new Local(s, x).hashCode();
    }

    static int tick(int n) {
        return n;
    }
}
