package r4;

/** Enum constants with a body, at arities 0, 1, 2 and 3. THREE's
 *  method holds a local class and an anonymous class that capture
 *  the method's variables. ONE switches on the enum. */
enum Arity {
    ZERO {
        int k() {
            return tick(0);
        }
    },
    ONE(1) {
        int k() {
            // The constant's own type is the anonymous subclass, so the
            // switch is on the enum type explicitly.
            Arity self = this;
            return switch (self) {
                case ZERO -> 0;
                case ONE -> 1;
                case TWO -> 2;
                case THREE -> 3;
            };
        }
    },
    TWO(2, "b") {
        final int captured = 9;
        Object held = new Base(captured, "b", 1L) {
            int v() {
                return captured + sum();
            }
        };

        int k() {
            return tick(2) + held.hashCode();
        }
    },
    THREE(3, "c", 4L) {
        int k(int n) {
            final int y = n + 1;
            final String s = "z";
            class Cap {
                Cap(String t) {
                    tick(t.length());
                }

                Cap(int m, String t) {
                    this(t);
                    tick(m);
                }

                int v() {
                    return y + s.length() + n;
                }
            }
            Object anon = new Base(n, s, 5L) {
                int v() {
                    return y + s.length() + n;
                }
            };
            return new Cap(n, s).v() + ((Base) anon).sum();
        }

        int k() {
            return k(3);
        }
    };

    Arity() {
        tick(10);
    }

    Arity(int a) {
        this();
        tick(a);
    }

    Arity(int a, String b) {
        this(a);
        tick(b.length());
    }

    Arity(int a, String b, long c) {
        this(a, b);
        tick((int) c);
    }

    int k() {
        return 0;
    }

    static int tick(int n) {
        return n;
    }
}
