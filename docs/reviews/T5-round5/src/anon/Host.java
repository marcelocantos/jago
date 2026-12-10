package anon;

/** An anonymous class, and an anonymous class inside a static nested
 *  class, both calling a private method and updating a private field. */
public class Host {
    private int n = 1;

    private void hidden() {}

    public int go() {
        Runnable r = new Runnable() {
            public void run() {
                hidden();
                n += 2;
                n++;
            }
        };
        r.run();
        return n;
    }

    public static class Nested {
        public int go(Host h) {
            new Runnable() {
                public void run() {
                    h.hidden();
                    h.n += 3;
                }
            }.run();
            return h.n;
        }
    }
}
