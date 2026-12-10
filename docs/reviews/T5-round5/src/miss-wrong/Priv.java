package rel;

/** The jar's accessor wraps hidden(). This source calls other()
 *  instead. The accessor rule must not treat access$ as "whatever
 *  private method the source wrote". */
public class Priv {
    private int secret = 1;
    private String name = "n";
    private static int shared = 7;

    private void hidden() {}

    private void other() {}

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
            o.other();
            hiddenStatic();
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
