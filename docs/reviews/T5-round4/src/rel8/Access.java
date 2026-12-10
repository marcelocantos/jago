package rel;

/** Private access that release 8 still lowers to access$ methods.
 *  The same source is compiled for 8, 11 and 21. */
public class Access {
    private int secret = 1;
    private String name = "n";

    private void hidden() {}

    private Access(int n) {
        this.secret = n;
    }

    public Access() {}

    public class Inner {
        public int read() {
            hidden();
            return secret + name.length();
        }

        public Access make() {
            return new Access(3);
        }
    }

    public static class Nested {
        public int read(Access o) {
            o.hidden();
            return o.secret + o.name.length();
        }

        public Access make() {
            return new Access(4);
        }
    }
}
