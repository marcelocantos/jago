package child;

/** Same accesses as the match program, plus Double.isNaN, which the
 *  jar never calls. The hook() calls still go through access$. */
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
                Double.isNaN(0.0);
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
