package r4;

import java.util.function.Supplier;

/** Anonymous classes with three superclass arguments, in a method,
 *  a lambda, an inner class, and as a subclass of an inner class.
 *  Also an anonymous subclass of Named, whose constructor is
 *  (String, int). */
public class Anons {
    static Object inMethod(int a, String b, long c) {
        final int extra = a + 1;
        return new Base(a, b, c) {
            int v() {
                return sum() + extra + b.length();
            }
        };
    }

    static Supplier<Object> inLambda(int a, String b, long c) {
        final int extra = 2;
        return () -> new Base(a, b, c) {
            int v() {
                return sum() + extra + a;
            }
        };
    }

    class Inner {
        Object make(int a, String b, long c) {
            final String tag = b + "!";
            return new Base(a, b, c) {
                int v() {
                    return tag.length() + a;
                }
            };
        }
    }

    static Object innerBase(Outer2 host, int a, String b, long c) {
        final int extra = a + b.length();
        return host.new InnerBase(a, b, c) {
            int v() {
                return a() + b().length() + extra;
            }
        };
    }

    static Object named(String s, int n) {
        final int extra = n + 1;
        return new Named(s, n) {
            int v() {
                return this.n + extra + s.length();
            }
        };
    }
}

class Outer2 {
    class InnerBase {
        private final int a;
        private final String b;
        private final long c;

        InnerBase(int a, String b, long c) {
            this.a = a;
            this.b = b;
            this.c = c;
        }

        int a() {
            return a;
        }

        String b() {
            return b;
        }

        long c() {
            return c;
        }
    }
}
