package rel;

/** Jar is rel/Priv compiled from the match source. This copy adds
 *  Math.incrementExact, which that jar never calls. */
public class Priv {
    private int secret = 1;
    private String name = "n";
    private static int shared = 7;

    private void hidden() {}

    private static void hiddenStatic() {}

    private Priv(int n) {
        this.secret = n;
    }

    public Priv() {}

    public class Inner {
        public int read() {
            hidden();
            hiddenStatic();
            secret = secret + 1;
            secret += 2;
            secret++;
            name = "z";
            return secret + name.length() + shared;
        }

        public Priv make() {
            return new Priv(3);
        }

        public Runnable later() {
            return () -> {
                hidden();
                secret += 4;
                shared++;
            };
        }
    }

    public static class Nested {
        public int read(Priv o) {
            o.hidden();
            hiddenStatic();
            Math.incrementExact(1);
            o.secret = 9;
            o.secret += 3;
            o.secret++;
            o.name = "q";
            return o.secret + o.name.length() + shared;
        }

        public Priv make() {
            return new Priv(4);
        }

        public Runnable later(Priv o) {
            return () -> {
                o.hidden();
                o.secret += 5;
                hiddenStatic();
            };
        }
    }
}
