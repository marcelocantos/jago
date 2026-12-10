package r3;

/** Canonical, compact, extra, nested and generic records. */
public class Records {
    record Canon(int x, String y) {
        Canon(int x, String y) {
            this.x = x;
            this.y = y == null ? "" : y.trim();
        }
    }

    record Compact(String y) {
        Compact {
            y = y == null ? tick("compactNull") : y.trim();
        }
    }

    record Extra(int n, String s) {
        Extra(int n) {
            this(n, tick("extraInt"));
        }

        Extra(String s) {
            this(s.length(), s);
        }
    }

    record Outer(int a) {
        record Inner(int b, Outer o) {
            Inner(int b) {
                this(b, new Outer(b));
            }
        }
    }

    record Box<T extends Number>(T value) {
        Box(int n) {
            this(box(n));
        }

        static <T extends Number> Box<T> of(T v) {
            return new Box<>(v);
        }
    }

    record Pair<A, B>(A a, B b) {
        Pair {
            tick("pairCompact");
        }

        Pair(A a) {
            this(a, null);
        }
    }

    record Nest<T>(T v) {
        record Inner<U>(U u, int n) {
            Inner(U u) {
                this(u, u == null ? 0 : 1);
            }
        }
    }

    void localRecord(int p) {
        record LR(int n, String s) {
            LR(int n) {
                this(n, "x" + n);
            }

            LR {
                s = s.trim();
            }
        }
        new LR(p);
        new LR(p, "y");
    }

    static String tick(String s) {
        return s;
    }

    @SuppressWarnings("unchecked")
    static <T extends Number> T box(int n) {
        return (T) Integer.valueOf(n);
    }
}
