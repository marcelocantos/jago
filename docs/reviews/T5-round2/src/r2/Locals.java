package r2;

/**
 * Local classes that capture nothing, one variable and several variables,
 * each with more than one constructor; a pair that differs only by a
 * trailing parameter; a constructor whose first parameter is the enclosing
 * type; and anonymous classes constructed with arguments.
 */
public class Locals {
    void instance(int cap1, String cap2) {
        class Zero {
            Zero(int n) {
                tick("zeroInt");
            }

            Zero(String s) {
                tick("zeroStr");
            }
        }

        int one = cap1;
        class One {
            One(int n) {
                int captured = one;
                tick("oneInt");
                use(captured);
            }

            One(String s) {
                int captured = one;
                tick("oneStr");
                use(captured + s.length());
            }
        }

        class Many {
            Many(int n) {
                int captured = one + cap2.length();
                tick("manyInt");
                use(captured + n);
            }

            Many(int n, int extra) {
                int captured = one + cap2.length();
                tick("manyIntInt");
                use(captured + n + extra);
            }
        }

        class Trail {
            Trail(int n) {
                int captured = cap2.length();
                tick("trailInt");
                use(captured + n);
            }

            Trail(int n, String extra) {
                int captured = cap2.length();
                tick("trailIntStr");
                use(captured + n + extra.length());
            }
        }

        class LooksOuter {
            LooksOuter(int n) {
                tick("lookInt");
                use(n);
            }

            LooksOuter(Locals self, int n) {
                tick("lookSelf");
                use(self.instanceValues() + n);
            }
        }

        new Zero(1);
        new Zero("a");
        new One(1);
        new One("a");
        new Many(1);
        new Many(1, 2);
        new Trail(1);
        new Trail(1, "e");
        new LooksOuter(1);
        new LooksOuter(this, 2);
    }

    static void stat(int cap) {
        class SZero {
            SZero(int n) {
                tick("szInt");
                use(n);
            }

            SZero(long n) {
                tick("szLong");
                use((int) n);
            }
        }

        class SConfuse {
            SConfuse(int n) {
                int captured = cap;
                tick("scInt");
                use(captured + n);
            }

            SConfuse(String head, int n) {
                int captured = cap;
                tick("scStrInt");
                use(captured + n + head.length());
            }
        }

        new SZero(1);
        new SZero(1L);
        new SConfuse(1);
        new SConfuse("e", 2);
    }

    void anon(int cap) {
        Base created = new Base(tick("anonArg")) {
            final int f = tick("anonField");

            {
                tick("anonBlock");
            }

            int buried() {
                int captured = cap;
                tick("anonMethod");
                return f + captured;
            }
        };
        Runnable run = new Runnable() {
            @Override
            public void run() {
                tick("anonRun");
            }
        };
        use(created.seed);
        run.run();
    }

    int instanceValues() {
        return 1;
    }

    static int tick(String tag) {
        tag.length();
        return tag.length();
    }

    static void use(int n) {
        if (n < 0) {
            tick("useNeg");
        }
    }
}
