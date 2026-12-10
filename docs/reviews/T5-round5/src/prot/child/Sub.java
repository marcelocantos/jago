package child;

/** Protected members of a superclass in another package, reached from
 *  an inner class, an inner class of an inner class, a static nested
 *  class, a lambda, and an anonymous class. The private constructor
 *  is the access$ marker-class form. */
public class Sub extends base.Super {
    public Sub() {
        super(1);
    }

    private Sub(int n) {
        super(n);
    }

    public class Mid {
        public class Inner {
            public int go() {
                Sub.super.hook();
                hook();
                n += 2;
                n++;
                stat();
                return bump(3);
            }

            public Sub make() {
                return new Sub(4);
            }
        }
    }

    public static class Nested {
        public int go(Sub s) {
            s.hook();
            s.n += 1;
            return s.bump(2);
        }

        public Runnable later(Sub s) {
            return () -> {
                s.hook();
                s.n += 5;
            };
        }
    }

    public int anon(Sub s) {
        new Runnable() {
            public void run() {
                s.hook();
                s.n++;
            }
        }.run();
        return s.n;
    }
}
